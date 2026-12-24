import 'package:path/path.dart' as p;
import 'package:sqflite/sqflite.dart';

import 'signal.dart';

/// Where a reading goes: the phone's device and the vehicle it recorded for,
/// which together pick the upload key.
typedef Scope = ({String deviceId, String vehicleId});

class StoredSignal {
  const StoredSignal(this.id, this.signal);

  final int id;
  final Signal signal;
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

  static Future<Outbox> open() async {
    final path = p.join(await getDatabasesPath(), 'outbox.db');
    return Outbox(await openDatabase(path, version: 1, onCreate: create));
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
        value REAL NOT NULL
      )
    ''');
    await db.execute('CREATE INDEX reading_scope ON $_table (device_id, vehicle_id, id)');
  }

  Future<List<int>> append(Scope scope, List<Signal> signals) async {
    if (signals.isEmpty) return const [];
    final batch = _db.batch();
    for (final s in signals) {
      batch.insert(_table, {
        'device_id': scope.deviceId,
        'vehicle_id': scope.vehicleId,
        'name': s.name,
        'ts': s.ts,
        'value': s.value,
      });
    }
    return (await batch.commit()).cast<int>();
  }

  Future<List<StoredSignal>> read(Scope scope, {required int afterId, required int limit}) async {
    final rows = await _db.query(
      _table,
      columns: ['id', 'name', 'ts', 'value'],
      where: 'device_id = ? AND vehicle_id = ? AND id > ?',
      whereArgs: [scope.deviceId, scope.vehicleId, afterId],
      orderBy: 'id',
      limit: limit,
    );
    return [
      for (final r in rows)
        StoredSignal(r['id']! as int, Signal(r['name']! as String, r['ts']! as int, (r['value']! as num).toDouble())),
    ];
  }

  Future<void> delete(List<int> ids) async {
    if (ids.isEmpty) return;
    final batch = _db.batch();
    for (var i = 0; i < ids.length; i += _sqlVariableLimit) {
      final chunk = ids.sublist(i, i + _sqlVariableLimit > ids.length ? ids.length : i + _sqlVariableLimit);
      batch.delete(_table, where: 'id IN (${List.filled(chunk.length, '?').join(',')})', whereArgs: chunk);
    }
    await batch.commit(noResult: true);
  }

  Future<void> deleteScope(Scope scope) =>
      _db.delete(_table, where: 'device_id = ? AND vehicle_id = ?', whereArgs: [scope.deviceId, scope.vehicleId]);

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
    return _db.rawDelete('DELETE FROM $_table WHERE id IN (SELECT id FROM $_table ORDER BY id LIMIT ?)', [excess]);
  }
}
