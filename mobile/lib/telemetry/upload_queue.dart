import 'dart:async';
import 'dart:collection';
import 'dart:math';

import 'outbox.dart';
import 'signal.dart';

/// Readings published together: all signals or all CAN frames, since each
/// kind has its own topic.
class Batch {
  Batch(this.seq, this.stored, {required this.frames});

  final int seq;
  final List<StoredReading> stored;
  final bool frames;

  /// The payload's size once published.
  int bytes = 0;
  DateTime? ackedAt;

  List<Reading> get readings => [for (final s in stored) s.reading];
}

/// One scope's readings on their way to the broker. The outbox on disk holds
/// every reading until it is acknowledged; memory holds a window of it, the
/// batches awaiting a broker ack, and recently acked batches that ingest may
/// still drop for a rate limit. A recording's own readings are tagged with it
/// as they are added; the queue still sends every reading of its scope.
/// Resending is safe because the signal table
/// replaces rows with the same key.
class UploadQueue {
  UploadQueue({
    required this._outbox,
    required this.scope,
    this.recordingId,
    this.window = 20000,
    this.recentLimit = 64,
    this.recentFor = const Duration(seconds: 10),
    this.trimEvery = 60,
  });

  final Outbox _outbox;
  final Scope scope;
  final String? recordingId;
  final int window;
  final int recentLimit;
  final Duration recentFor;
  final int trimEvery;

  /// Kept apart by kind so that one interleaving with the other does not cut
  /// batches short.
  final _signals = ListQueue<StoredReading>();
  final _frames = ListQueue<StoredReading>();
  final _inFlight = <int, Batch>{};
  final _recent = <int, Batch>{};
  Future<void> _work = Future.value();
  int _nextSeq = 1;
  int _cursor = 0;
  bool _behindDisk = true;
  bool _refilling = false;
  int _stored = 0;
  int _recentRows = 0;
  int _appends = 0;

  int sent = 0;
  int dropped = 0;

  /// Called when a background write or refill changes what is queued.
  void Function()? onChange;
  void Function(Object error)? onError;

  /// Called with each acknowledged batch's reading count and payload size.
  void Function(int signals, int bytes)? onSent;

  int get _pending => _signals.length + _frames.length;
  ListQueue<StoredReading> _queueOf(StoredReading r) => r.reading is CanFrame ? _frames : _signals;

  int get queued => max(0, _stored - _recentRows);
  int get inFlightBatches => _inFlight.length;
  bool get isEmpty => queued <= 0;

  /// Serializes outbox work so the memory window and the cursor always agree
  /// with what is on disk.
  Future<void> _serial(Future<void> Function() task) {
    final next = _work.then((_) => task()).catchError((Object e) => onError?.call(e));
    _work = next;
    return next;
  }

  Future<void> open() => _serial(() async {
    _stored = await _outbox.count(scope);
    await _load();
  });

  Future<void> add(List<Reading> readings) => _serial(() async {
    final ids = await _outbox.append(scope, readings, recordingId: recordingId);
    _stored += ids.length;
    if (!_behindDisk && _pending + ids.length <= window) {
      for (final (i, id) in ids.indexed) {
        final stored = StoredReading(id, readings[i]);
        _queueOf(stored).add(stored);
      }
      if (ids.isNotEmpty) _cursor = ids.last;
    } else {
      _behindDisk = true;
    }
    if (++_appends % trimEvery == 0) {
      final trimmed = await _outbox.trim();
      if (trimmed > 0) {
        dropped += trimmed;
        _stored = await _outbox.count(scope);
      }
    }
    onChange?.call();
  });

  Future<void> _load() async {
    final room = window - _pending;
    if (!_behindDisk || room <= 0) return;
    final rows = await _outbox.read(scope, afterId: _cursor, limit: room);
    for (final r in rows) {
      _queueOf(r).add(r);
    }
    if (rows.isNotEmpty) _cursor = rows.last.id;
    if (rows.length < room) _behindDisk = false;
  }

  void _refillIfLow() {
    if (!_behindDisk || _refilling || _pending > window ~/ 2) return;
    _refilling = true;
    unawaited(
      _serial(() async {
        await _load();
        _refilling = false;
        onChange?.call();
      }),
    );
  }

  /// The next batch of whichever kind has waited longest. [maxBytes] bounds
  /// the CAN payloads in one, which unlike signals vary widely in size.
  Batch? take({int max = 2000, int maxBytes = 200000}) {
    _expireRecent();
    _refillIfLow();
    if (_pending == 0) return null;
    final frames = _signals.isEmpty || (_frames.isNotEmpty && _frames.first.id < _signals.first.id);
    final from = frames ? _frames : _signals;
    final stored = <StoredReading>[];
    var bytes = 0;
    while (stored.length < max && bytes < maxBytes && from.isNotEmpty) {
      final next = from.removeFirst();
      if (next.reading case final CanFrame frame) bytes += frame.data.length;
      stored.add(next);
    }
    final batch = Batch(_nextSeq++, stored, frames: frames);
    _inFlight[batch.seq] = batch;
    return batch;
  }

  /// Acked batches leave the outbox only once they age out of the recent set,
  /// so a rate-limited batch can still be resent after a restart.
  void acknowledge(int seq) {
    final batch = _inFlight.remove(seq);
    if (batch == null) return;
    sent += batch.stored.length;
    batch.ackedAt = DateTime.now();
    _recent[seq] = batch;
    _recentRows += batch.stored.length;
    onSent?.call(batch.stored.length, batch.bytes);
    _expireRecent();
  }

  void _expireRecent() {
    final cutoff = DateTime.now().subtract(recentFor);
    final expired = <Batch>[];
    while (_recent.isNotEmpty) {
      final oldest = _recent.values.first;
      if (_recent.length <= recentLimit && oldest.ackedAt!.isAfter(cutoff)) break;
      _recent.remove(oldest.seq);
      _recentRows -= oldest.stored.length;
      expired.add(oldest);
    }
    if (expired.isNotEmpty) unawaited(_forget(expired));
  }

  Future<void> _forget(List<Batch> batches) => _serial(() async {
    await _outbox.delete([for (final b in batches) ...b.stored.map((s) => s.id)]);
    _stored -= batches.fold(0, (n, b) => n + b.stored.length);
  });

  /// Puts a batch back at the front, whether it is still unacked or ingest
  /// dropped it after the broker acked. Returns false once it is too old.
  bool retry(int seq) {
    final unacked = _inFlight.remove(seq);
    final batch = unacked ?? _recent.remove(seq);
    if (batch == null) return false;
    if (unacked == null) {
      sent -= batch.stored.length;
      _recentRows -= batch.stored.length;
    }
    for (final s in batch.stored.reversed) {
      _queueOf(s).addFirst(s);
    }
    return true;
  }

  /// Puts back [seq] and every acked batch sent after it, in order.
  void retryFrom(int seq) {
    final seqs = _recent.keys.where((s) => s >= seq).toList()..sort();
    for (final s in seqs.reversed) {
      retry(s);
    }
  }

  /// A dropped connection loses every unacked batch, so all go back in order.
  void retryInFlight() {
    final seqs = _inFlight.keys.toList()..sort();
    for (final seq in seqs.reversed) {
      retry(seq);
    }
  }

  /// Deletes what the broker acknowledged and leaves the rest in the outbox.
  Future<void> close() async {
    final acked = _recent.values.toList();
    _recent.clear();
    _recentRows = 0;
    await _forget(acked);
  }
}
