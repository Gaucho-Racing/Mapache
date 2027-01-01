import 'dart:io';

import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';
import 'package:sqflite/sqflite.dart';

import '../telemetry/outbox.dart';

class LocalVideo {
  const LocalVideo({
    required this.localId,
    required this.recordingId,
    required this.scope,
    required this.dir,
    this.remoteId,
    required this.codec,
    required this.width,
    required this.height,
    required this.startedAtUs,
    this.endedAtUs,
    this.initPath,
    this.initSize,
    required this.initDone,
    required this.finished,
    this.problem,
  });

  factory LocalVideo.fromRow(Map<String, Object?> r, String Function(String) resolve) => LocalVideo(
    localId: r['local_id']! as String,
    recordingId: (r['recording_id'] ?? r['local_id'])! as String,
    scope: (deviceId: r['device_id']! as String, vehicleId: r['vehicle_id']! as String),
    dir: resolve(r['dir']! as String),
    remoteId: r['remote_id'] as String?,
    codec: r['codec']! as String,
    width: r['width']! as int,
    height: r['height']! as int,
    startedAtUs: r['started_at_us']! as int,
    endedAtUs: r['ended_at_us'] as int?,
    initPath: switch (r['init_path']) {
      final String path => resolve(path),
      _ => null,
    },
    initSize: r['init_size'] as int?,
    initDone: r['init_done'] == 1,
    finished: r['finished'] == 1,
    problem: r['problem'] as String?,
  );

  final String localId;

  /// The recording this video belongs to. A recording has more than one
  /// video when the camera was paused, as it is while the app is in the
  /// background.
  final String recordingId;
  final Scope scope;
  final String dir;
  final String? remoteId;
  final String codec;
  final int width;
  final int height;
  final int startedAtUs;
  final int? endedAtUs;
  final String? initPath;
  final int? initSize;
  final bool initDone;
  final bool finished;

  /// Why media will not take this video. Its files stay on the phone.
  final String? problem;

  bool get recording => endedAtUs == null;

  /// Which video of its recording this is, counting from 1.
  int get part => localId == recordingId ? 1 : int.tryParse(localId.split('_').last) ?? 1;
}

/// Where a video's segments stand, for listing it with its recording.
class VideoSummary {
  const VideoSummary({
    required this.parts,
    required this.scope,
    required this.startedAt,
    this.endedAt,
    required this.recording,
    required this.finished,
    this.problem,
    required this.segments,
    required this.uploaded,
    required this.pending,
    required this.retrying,
    required this.rejected,
    required this.bytes,
    required this.pendingBytes,
  });

  factory VideoSummary.fromRow(Map<String, Object?> r) => VideoSummary(
    parts: {r['local_id']! as String},
    scope: (deviceId: r['device_id']! as String, vehicleId: r['vehicle_id']! as String),
    startedAt: DateTime.fromMicrosecondsSinceEpoch(r['started_at_us']! as int),
    endedAt: switch (r['ended_at_us']) {
      final int us => DateTime.fromMicrosecondsSinceEpoch(us),
      _ => null,
    },
    recording: r['ended_at_us'] == null,
    finished: r['finished'] == 1,
    problem: r['problem'] as String?,
    segments: r['segments']! as int,
    uploaded: r['uploaded']! as int,
    pending: r['pending']! as int,
    retrying: r['retrying']! as int,
    rejected: r['rejected']! as int,
    bytes: r['bytes']! as int,
    pendingBytes: r['pending_bytes']! as int,
  );

  /// The local ids of the videos summed up here.
  final Set<String> parts;
  final Scope scope;
  final DateTime startedAt;
  final DateTime? endedAt;
  final bool recording;
  final bool finished;
  final String? problem;
  final int segments;
  final int uploaded;

  /// Segments still to send, [retrying] among them.
  final int pending;
  final int retrying;
  final int rejected;
  final int bytes;
  final int pendingBytes;

  VideoSummary merge(VideoSummary o) => VideoSummary(
    parts: {...parts, ...o.parts},
    scope: scope,
    startedAt: startedAt.isBefore(o.startedAt) ? startedAt : o.startedAt,
    endedAt: switch ((endedAt, o.endedAt)) {
      (final a?, final b?) => a.isAfter(b) ? a : b,
      _ => null,
    },
    recording: recording || o.recording,
    finished: finished && o.finished,
    problem: problem ?? o.problem,
    segments: segments + o.segments,
    uploaded: uploaded + o.uploaded,
    pending: pending + o.pending,
    retrying: retrying + o.retrying,
    rejected: rejected + o.rejected,
    bytes: bytes + o.bytes,
    pendingBytes: pendingBytes + o.pendingBytes,
  );
}

enum SegmentStatus { uploaded, waiting, retrying, rejected }

class LocalSegment {
  const LocalSegment({
    required this.seq,
    required this.path,
    required this.sizeBytes,
    required this.startedAtUs,
    required this.durationUs,
    this.uploadedAtUs,
    this.attempts = 0,
    this.lastError,
    this.rejected = false,
  });

  factory LocalSegment.fromRow(Map<String, Object?> r, String Function(String) resolve) => LocalSegment(
    seq: r['seq']! as int,
    path: resolve(r['path']! as String),
    sizeBytes: r['size_bytes']! as int,
    startedAtUs: r['started_at_us']! as int,
    durationUs: r['duration_us']! as int,
    uploadedAtUs: r['uploaded_at_us'] as int?,
    attempts: r['attempts']! as int,
    lastError: r['last_error'] as String?,
    rejected: r['rejected'] == 1,
  );

  final int seq;
  final String path;
  final int sizeBytes;
  final int startedAtUs;
  final int durationUs;
  final int? uploadedAtUs;
  final int attempts;
  final String? lastError;

  /// Media refused this segment for good; the file is kept on the phone.
  final bool rejected;

  SegmentStatus get status => switch (this) {
    LocalSegment(uploadedAtUs: _?) => SegmentStatus.uploaded,
    LocalSegment(rejected: true) => SegmentStatus.rejected,
    LocalSegment(attempts: > 0) => SegmentStatus.retrying,
    _ => SegmentStatus.waiting,
  };
}

/// Videos recorded on this phone and every segment of them. A segment's file
/// is deleted only once media confirms it has the upload; anything that has
/// not uploaded, including what media refuses, stays on disk. Paths are kept
/// relative to [root], because iOS moves the app's data directory when the
/// app is updated.
class VideoStore {
  VideoStore(this._db, this.root);

  final Database _db;

  /// Where each video's files live, one directory per video.
  final Directory root;

  /// How long a fully uploaded video stays listed.
  static const keepUploaded = Duration(days: 7);

  static Future<VideoStore> open() async {
    final support = await getApplicationSupportDirectory();
    final root = Directory(p.join(support.path, 'videos'));
    await root.create(recursive: true);
    final db = await openDatabase(
      p.join(await getDatabasesPath(), 'video.db'),
      version: 3,
      onCreate: _create,
      onUpgrade: _upgrade,
    );
    return VideoStore(db, root);
  }

  /// Version 1 stored absolute paths, which broke on every app update: the
  /// files were still there, but uploads called them missing and gave up.
  static Future<void> _upgrade(Database db, int from, int to) async {
    if (from < 2) {
      String relative(String column) =>
          "$column = substr($column, instr($column, '/videos/') + 8) WHERE instr($column, '/videos/') > 0";
      await db.execute('UPDATE video SET ${relative('dir')}');
      await db.execute('UPDATE video SET ${relative('init_path')}');
      await db.execute('UPDATE segment SET ${relative('path')}');
      await db.execute(
        "UPDATE video SET problem = NULL WHERE problem = 'The first segment of this video is missing from the phone.'",
      );
      await db.execute(
        "UPDATE segment SET rejected = 0, attempts = 0, last_error = NULL WHERE last_error = 'The file is missing from the phone.'",
      );
    }
    if (from < 3) {
      await db.execute('ALTER TABLE video ADD COLUMN recording_id TEXT');
      await db.execute('UPDATE video SET recording_id = local_id');
    }
  }

  String _relative(String path) {
    final at = path.indexOf('/videos/');
    return at < 0 ? path : path.substring(at + '/videos/'.length);
  }

  String _resolve(String stored) => p.isAbsolute(stored) ? stored : p.join(root.path, stored);

  /// Gives up on a video media would not take, so the next pass tries again.
  Future<void> clearProblem(String localId) => _update(localId, {'problem': null});

  static Future<void> _create(Database db, int version) async {
    await db.execute('''
      CREATE TABLE video (
        local_id TEXT PRIMARY KEY,
        recording_id TEXT,
        device_id TEXT NOT NULL,
        vehicle_id TEXT NOT NULL,
        dir TEXT NOT NULL,
        remote_id TEXT,
        codec TEXT NOT NULL,
        width INTEGER NOT NULL,
        height INTEGER NOT NULL,
        started_at_us INTEGER NOT NULL,
        ended_at_us INTEGER,
        init_path TEXT,
        init_size INTEGER,
        init_done INTEGER NOT NULL DEFAULT 0,
        finished INTEGER NOT NULL DEFAULT 0,
        problem TEXT,
        created_at INTEGER NOT NULL
      )
    ''');
    await db.execute('''
      CREATE TABLE segment (
        local_id TEXT NOT NULL,
        seq INTEGER NOT NULL,
        path TEXT NOT NULL,
        size_bytes INTEGER NOT NULL,
        started_at_us INTEGER NOT NULL,
        duration_us INTEGER NOT NULL,
        uploaded_at_us INTEGER,
        attempts INTEGER NOT NULL DEFAULT 0,
        last_error TEXT,
        rejected INTEGER NOT NULL DEFAULT 0,
        PRIMARY KEY (local_id, seq)
      )
    ''');
  }

  Future<void> addVideo({
    required String localId,
    required String recordingId,
    required Scope scope,
    required String dir,
    required String codec,
    required int width,
    required int height,
    required int startedAtUs,
  }) => _db.insert('video', {
    'local_id': localId,
    'recording_id': recordingId,
    'device_id': scope.deviceId,
    'vehicle_id': scope.vehicleId,
    'dir': _relative(dir),
    'codec': codec,
    'width': width,
    'height': height,
    'started_at_us': startedAtUs,
    'created_at': DateTime.now().microsecondsSinceEpoch,
  });

  Future<void> setInit(String localId, {required String path, required int sizeBytes}) =>
      _update(localId, {'init_path': _relative(path), 'init_size': sizeBytes});

  Future<void> addSegment(String localId, LocalSegment s) => _db.insert('segment', {
    'local_id': localId,
    'seq': s.seq,
    'path': _relative(s.path),
    'size_bytes': s.sizeBytes,
    'started_at_us': s.startedAtUs,
    'duration_us': s.durationUs,
  }, conflictAlgorithm: ConflictAlgorithm.ignore);

  Future<void> end(String localId, int endedAtUs) => _update(localId, {'ended_at_us': endedAtUs});

  /// The end of the video's last saved segment, if it has one.
  Future<int?> lastSegmentEnd(String localId) async => Sqflite.firstIntValue(
    await _db.rawQuery('SELECT MAX(started_at_us + duration_us) FROM segment WHERE local_id = ?', [localId]),
  );

  Future<void> setRemote(String localId, String remoteId) => _update(localId, {'remote_id': remoteId});

  /// Drops the remote video, so the next upload pass creates a new one.
  Future<void> forgetRemote(String localId) => _update(localId, {'remote_id': null});

  /// Whether media has any part of the video yet.
  Future<bool> anyUploaded(String localId) async {
    final uploaded = await _db.rawQuery(
      'SELECT COUNT(*) FROM segment WHERE local_id = ? AND uploaded_at_us IS NOT NULL',
      [localId],
    );
    return (Sqflite.firstIntValue(uploaded) ?? 0) > 0;
  }

  /// Ends videos left open when the app was killed while recording, at their
  /// last saved segment, so they finish uploading. [except] is the video
  /// being recorded right now, if any.
  Future<void> sealInterrupted({String? except}) async {
    final open = await _db.query('video', columns: ['local_id', 'started_at_us'], where: 'ended_at_us IS NULL');
    for (final r in open) {
      final localId = r['local_id']! as String;
      if (localId == except) continue;
      await end(localId, await lastSegmentEnd(localId) ?? r['started_at_us']! as int);
    }
  }

  Future<void> setProblem(String localId, String problem) => _update(localId, {'problem': problem});

  Future<void> initUploaded(LocalVideo v) async {
    await _update(v.localId, {'init_done': 1});
    await _deleteFile(v.initPath);
  }

  Future<void> finished(String localId) => _update(localId, {'finished': 1});

  Future<void> segmentUploaded(String localId, LocalSegment s) async {
    await _segment(localId, s.seq, {'uploaded_at_us': DateTime.now().microsecondsSinceEpoch, 'last_error': null});
    await _deleteFile(s.path);
  }

  Future<void> segmentFailed(String localId, LocalSegment s, String error) =>
      _segment(localId, s.seq, {'attempts': s.attempts + 1, 'last_error': error});

  Future<void> segmentRejected(String localId, LocalSegment s, String error) =>
      _segment(localId, s.seq, {'attempts': s.attempts + 1, 'last_error': error, 'rejected': 1});

  Future<void> _segment(String localId, int seq, Map<String, Object?> values) =>
      _db.update('segment', values, where: 'local_id = ? AND seq = ?', whereArgs: [localId, seq]);

  Future<void> _update(String localId, Map<String, Object?> values) =>
      _db.update('video', values, where: 'local_id = ?', whereArgs: [localId]);

  Future<List<LocalVideo>> videos() async =>
      (await _db.query('video', orderBy: 'created_at')).map((r) => LocalVideo.fromRow(r, _resolve)).toList();

  /// Every segment of the video, uploaded or not, in order.
  Future<List<LocalSegment>> segments(String localId) async => (await _db.query(
    'segment',
    where: 'local_id = ?',
    whereArgs: [localId],
    orderBy: 'seq',
  )).map((r) => LocalSegment.fromRow(r, _resolve)).toList();

  /// Segments still to send: not uploaded and not refused by media.
  Future<List<LocalSegment>> unsent(String localId) async => (await _db.query(
    'segment',
    where: 'local_id = ? AND uploaded_at_us IS NULL AND rejected = 0',
    whereArgs: [localId],
    orderBy: 'seq',
  )).map((r) => LocalSegment.fromRow(r, _resolve)).toList();

  Future<int> pendingSegments() async =>
      Sqflite.firstIntValue(
        await _db.rawQuery('SELECT COUNT(*) FROM segment WHERE uploaded_at_us IS NULL AND rejected = 0'),
      ) ??
      0;

  /// Video per recording, every part of it summed up.
  Future<Map<String, VideoSummary>> summaries() async {
    final rows = await _db.rawQuery('''
      SELECT v.local_id, COALESCE(v.recording_id, v.local_id) AS recording_id, v.device_id, v.vehicle_id, v.started_at_us, v.ended_at_us, v.finished, v.problem,
        COUNT(s.seq) AS segments,
        COALESCE(SUM(s.uploaded_at_us IS NOT NULL), 0) AS uploaded,
        COALESCE(SUM(s.uploaded_at_us IS NULL AND s.rejected = 0), 0) AS pending,
        COALESCE(SUM(s.uploaded_at_us IS NULL AND s.rejected = 0 AND s.attempts > 0), 0) AS retrying,
        COALESCE(SUM(s.rejected), 0) AS rejected,
        COALESCE(SUM(s.size_bytes), 0) AS bytes,
        COALESCE(SUM(CASE WHEN s.uploaded_at_us IS NULL AND s.rejected = 0 THEN s.size_bytes ELSE 0 END), 0)
          AS pending_bytes
      FROM video v LEFT JOIN segment s ON s.local_id = v.local_id
      GROUP BY v.local_id
    ''');
    final byRecording = <String, VideoSummary>{};
    for (final r in rows) {
      final summary = VideoSummary.fromRow(r);
      byRecording.update(r['recording_id']! as String, (s) => s.merge(summary), ifAbsent: () => summary);
    }
    return byRecording;
  }

  /// Forgets videos that finished uploading more than [keepUploaded] ago.
  /// Only videos with nothing left on the phone qualify.
  Future<void> prune() async {
    final cutoff = DateTime.now().subtract(keepUploaded).microsecondsSinceEpoch;
    final done = await _db.rawQuery(
      '''
      SELECT v.local_id, v.dir FROM video v
      WHERE v.finished = 1 AND v.init_done = 1 AND v.ended_at_us < ?
        AND NOT EXISTS (SELECT 1 FROM segment s WHERE s.local_id = v.local_id AND s.uploaded_at_us IS NULL)
      ''',
      [cutoff],
    );
    for (final r in done) {
      final localId = r['local_id']! as String;
      await _db.delete('segment', where: 'local_id = ?', whereArgs: [localId]);
      await _db.delete('video', where: 'local_id = ?', whereArgs: [localId]);
      await _deleteEmptyDir(_resolve(r['dir']! as String));
    }
  }

  /// Deletes empty directories left by recordings that never produced a
  /// frame. Directories holding any file are kept.
  Future<void> sweep() async {
    final known = {for (final v in await videos()) v.dir};
    await for (final entry in root.list()) {
      if (entry is Directory && !known.contains(entry.path)) await _deleteEmptyDir(entry.path);
    }
  }

  Future<void> _deleteFile(String? path) async {
    if (path == null) return;
    final file = File(path);
    if (await file.exists()) await file.delete();
  }

  Future<void> _deleteEmptyDir(String path) async {
    final dir = Directory(path);
    if (await dir.exists() && await dir.list().isEmpty) await dir.delete();
  }
}
