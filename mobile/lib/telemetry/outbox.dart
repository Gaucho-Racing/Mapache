import 'dart:convert';

import 'package:path/path.dart' as p;
import 'package:sqflite/sqflite.dart';

import 'signal.dart';

/// Where a reading goes: the phone's device and the vehicle it recorded for,
/// which together pick the upload key.
typedef Scope = ({String deviceId, String vehicleId});

class StoredReading {
  const StoredReading(this.id, this.reading);

  final int id;
  final Reading reading;
}

/// One press of record: when it ran and what became of its readings.
class Recording {
  const Recording({
    required this.id,
    required this.scope,
    required this.startedAt,
    this.endedAt,
    required this.collected,
    required this.sent,
    required this.dropped,
    required this.pending,
    required this.video,
  });

  factory Recording.fromRow(Map<String, Object?> r) {
    DateTime? time(Object? us) => us is int ? DateTime.fromMicrosecondsSinceEpoch(us) : null;
    return Recording(
      id: r['id']! as String,
      scope: (deviceId: r['device_id']! as String, vehicleId: r['vehicle_id']! as String),
      startedAt: time(r['started_at_us'])!,
      endedAt: time(r['ended_at_us']),
      collected: r['collected']! as int,
      sent: r['sent']! as int,
      dropped: r['dropped']! as int,
      pending: r['pending']! as int,
      video: r['video'] == 1,
    );
  }

  final String id;
  final Scope scope;
  final DateTime startedAt;
  final DateTime? endedAt;
  final int collected;
  final int sent;

  /// Readings dropped because the phone ran out of room, or discarded when
  /// the vehicle was disconnected.
  final int dropped;

  /// Readings still on the phone, waiting for the broker.
  final int pending;

  /// Whether the recording included video, which shares its id.
  final bool video;
}

/// Readings kept on disk from the moment they are collected until the broker
/// acknowledges them, so a dropout, a stop or a killed app loses nothing.
class Outbox {
  Outbox(this._db, {this.maxRows = 1000000});

  final Database _db;

  /// About a day of recording; past it the oldest readings are dropped.
  final int maxRows;

  static const _table = 'reading';
  static const _sqlVariableLimit = 500;

  /// How long a recording with nothing left to send stays listed.
  static const keepRecordings = Duration(days: 30);

  static Future<Outbox> open() async {
    final path = p.join(await getDatabasesPath(), 'outbox.db');
    final outbox = Outbox(await openDatabase(path, version: 3, onCreate: create, onUpgrade: _upgrade));
    await outbox._recover();
    return outbox;
  }

  /// AUTOINCREMENT keeps ids from being reused, so an id cursor never skips
  /// or repeats a reading after older rows are deleted.
  static Future<void> create(Database db, int version) async {
    await db.execute('''
      CREATE TABLE $_table (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        device_id TEXT NOT NULL,
        vehicle_id TEXT NOT NULL,
        name TEXT NOT NULL,
        ts INTEGER NOT NULL,
        value REAL NOT NULL,
        recording_id TEXT,
        frame TEXT
      )
    ''');
    await db.execute('CREATE INDEX reading_scope ON $_table (device_id, vehicle_id, id)');
    await _createRecordings(db);
  }

  static Future<void> _upgrade(Database db, int from, int to) async {
    if (from < 2) {
      await db.execute('ALTER TABLE $_table ADD COLUMN recording_id TEXT');
      await _createRecordings(db);
    }
    if (from < 3) await db.execute('ALTER TABLE $_table ADD COLUMN frame TEXT');
  }

  static Future<void> _createRecordings(Database db) async {
    await db.execute('''
      CREATE TABLE recording (
        id TEXT PRIMARY KEY,
        device_id TEXT NOT NULL,
        vehicle_id TEXT NOT NULL,
        started_at_us INTEGER NOT NULL,
        ended_at_us INTEGER,
        last_at_us INTEGER NOT NULL,
        collected INTEGER NOT NULL DEFAULT 0,
        sent INTEGER NOT NULL DEFAULT 0,
        dropped INTEGER NOT NULL DEFAULT 0,
        video INTEGER NOT NULL DEFAULT 0
      )
    ''');
    await db.execute('CREATE INDEX reading_recording ON $_table (recording_id)');
  }

  /// Recordings the app was killed during end when they last saved a reading.
  Future<void> _recover() async {
    await _db.rawUpdate('UPDATE recording SET ended_at_us = last_at_us WHERE ended_at_us IS NULL');
    final cutoff = DateTime.now().subtract(keepRecordings).microsecondsSinceEpoch;
    await _db.rawDelete(
      'DELETE FROM recording WHERE ended_at_us < ? '
      'AND NOT EXISTS (SELECT 1 FROM $_table WHERE recording_id = recording.id)',
      [cutoff],
    );
  }

  static int _now() => DateTime.now().microsecondsSinceEpoch;

  Future<void> startRecording(String id, Scope scope, {required bool video}) => _db.insert('recording', {
    'id': id,
    'device_id': scope.deviceId,
    'vehicle_id': scope.vehicleId,
    'started_at_us': _now(),
    'last_at_us': _now(),
    'video': video ? 1 : 0,
  });

  Future<void> endRecording(String id) =>
      _db.update('recording', {'ended_at_us': _now()}, where: 'id = ? AND ended_at_us IS NULL', whereArgs: [id]);

  /// Forgets a recording that never got going, or ends it if it collected anything.
  Future<void> discardRecording(String id) async {
    final deleted = await _db.delete('recording', where: 'id = ? AND collected = 0', whereArgs: [id]);
    if (deleted == 0) await endRecording(id);
  }

  /// Recordings newest first, each with how many readings it still holds.
  Future<List<Recording>> recordings({int limit = 50}) async {
    final rows = await _db.rawQuery(
      'SELECT r.*, (SELECT COUNT(*) FROM $_table WHERE recording_id = r.id) AS pending '
      'FROM recording r ORDER BY r.started_at_us DESC LIMIT ?',
      [limit],
    );
    return rows.map(Recording.fromRow).toList();
  }

  /// Readings saved before recordings were tracked.
  Future<int> untracked() async =>
      Sqflite.firstIntValue(await _db.rawQuery('SELECT COUNT(*) FROM $_table WHERE recording_id IS NULL')) ?? 0;

  Future<List<int>> append(Scope scope, List<Reading> readings, {String? recordingId}) async {
    if (readings.isEmpty) return const [];
    final batch = _db.batch();
    for (final r in readings) {
      batch.insert(_table, {
        'device_id': scope.deviceId,
        'vehicle_id': scope.vehicleId,
        'ts': r.ts,
        'recording_id': recordingId,
        ...switch (r) {
          Signal() => {'name': r.name, 'value': r.value},
          CanFrame() => {'name': '', 'value': 0, 'frame': jsonEncode(r)},
        },
      });
    }
    if (recordingId != null) {
      batch.rawUpdate('UPDATE recording SET collected = collected + ?, last_at_us = ? WHERE id = ?', [
        readings.length,
        _now(),
        recordingId,
      ]);
    }
    return (await batch.commit()).take(readings.length).cast<int>().toList();
  }

  Future<List<StoredReading>> read(Scope scope, {required int afterId, required int limit}) async {
    final rows = await _db.query(
      _table,
      columns: ['id', 'name', 'ts', 'value', 'frame'],
      where: 'device_id = ? AND vehicle_id = ? AND id > ?',
      whereArgs: [scope.deviceId, scope.vehicleId, afterId],
      orderBy: 'id',
      limit: limit,
    );
    return [
      for (final r in rows)
        StoredReading(r['id']! as int, switch (r['frame']) {
          final String frame => CanFrame.fromJson(jsonDecode(frame) as Map<String, dynamic>),
          _ => Signal(r['name']! as String, r['ts']! as int, (r['value']! as num).toDouble()),
        }),
    ];
  }

  /// Removes readings the broker acknowledged and counts them as sent.
  Future<void> delete(List<int> ids) async {
    if (ids.isEmpty) return;
    const chunkSize = _sqlVariableLimit ~/ 2;
    await _db.transaction((txn) async {
      for (var i = 0; i < ids.length; i += chunkSize) {
        final chunk = ids.sublist(i, i + chunkSize > ids.length ? ids.length : i + chunkSize);
        final marks = List.filled(chunk.length, '?').join(',');
        await txn.rawUpdate(
          'UPDATE recording SET sent = sent + '
          '(SELECT COUNT(*) FROM $_table WHERE recording_id = recording.id AND id IN ($marks)) '
          'WHERE id IN (SELECT recording_id FROM $_table WHERE id IN ($marks))',
          [...chunk, ...chunk],
        );
        await txn.rawDelete('DELETE FROM $_table WHERE id IN ($marks)', chunk);
      }
    });
  }

  Future<void> deleteScope(Scope scope) => _db.transaction((txn) async {
    final args = [scope.deviceId, scope.vehicleId];
    await txn.rawUpdate(
      'UPDATE recording SET dropped = dropped + '
      '(SELECT COUNT(*) FROM $_table WHERE recording_id = recording.id) '
      'WHERE device_id = ? AND vehicle_id = ?',
      args,
    );
    await txn.delete(_table, where: 'device_id = ? AND vehicle_id = ?', whereArgs: args);
  });

  Future<int> count(Scope scope) async =>
      Sqflite.firstIntValue(
        await _db.rawQuery('SELECT COUNT(*) FROM $_table WHERE device_id = ? AND vehicle_id = ?', [
          scope.deviceId,
          scope.vehicleId,
        ]),
      ) ??
      0;

  Future<Map<Scope, int>> pending() async {
    final rows = await _db.rawQuery(
      'SELECT device_id, vehicle_id, COUNT(*) AS n FROM $_table GROUP BY device_id, vehicle_id ORDER BY MIN(id)',
    );
    return {
      for (final r in rows)
        (deviceId: r['device_id']! as String, vehicleId: r['vehicle_id']! as String): r['n']! as int,
    };
  }

  /// Drops the oldest readings past [maxRows] and returns how many went.
  Future<int> trim() async {
    final total = Sqflite.firstIntValue(await _db.rawQuery('SELECT COUNT(*) FROM $_table')) ?? 0;
    final excess = total - maxRows;
    if (excess <= 0) return 0;
    return _db.transaction((txn) async {
      await txn.rawUpdate(
        'UPDATE recording SET dropped = dropped + (SELECT COUNT(*) FROM '
        '(SELECT recording_id FROM $_table ORDER BY id LIMIT ?) oldest WHERE oldest.recording_id = recording.id)',
        [excess],
      );
      return txn.rawDelete('DELETE FROM $_table WHERE id IN (SELECT id FROM $_table ORDER BY id LIMIT ?)', [excess]);
    });
  }
}
