import 'dart:collection';

import 'signal.dart';

class Batch {
  Batch(this.seq, this.signals);

  final int seq;
  final List<Signal> signals;
}

/// Readings waiting to be sent, batches awaiting a broker ack, and recently
/// acked batches that ingest may still drop for a rate limit. Resending is
/// safe because the signal table replaces rows with the same key.
class UploadQueue {
  UploadQueue({this.maxQueued = 200000, this.recentLimit = 64});

  final int maxQueued;
  final int recentLimit;

  final _pending = ListQueue<Signal>();
  final _inFlight = <int, Batch>{};
  final _recent = <int, Batch>{};
  int _nextSeq = 1;

  int sent = 0;
  int dropped = 0;

  int get queued => _pending.length + _inFlight.values.fold(0, (n, b) => n + b.signals.length);
  int get inFlightBatches => _inFlight.length;
  bool get isEmpty => _pending.isEmpty && _inFlight.isEmpty;

  void add(Iterable<Signal> signals) {
    _pending.addAll(signals);
    while (_pending.length > maxQueued) {
      _pending.removeFirst();
      dropped++;
    }
  }

  Batch? take({int max = 2000}) {
    if (_pending.isEmpty) return null;
    final signals = <Signal>[];
    while (signals.length < max && _pending.isNotEmpty) {
      signals.add(_pending.removeFirst());
    }
    final batch = Batch(_nextSeq++, signals);
    _inFlight[batch.seq] = batch;
    return batch;
  }

  void acknowledge(int seq) {
    final batch = _inFlight.remove(seq);
    if (batch == null) return;
    sent += batch.signals.length;
    _recent[seq] = batch;
    while (_recent.length > recentLimit) {
      _recent.remove(_recent.keys.first);
    }
  }

  /// Puts a batch back at the front, whether it is still unacked or ingest
  /// dropped it after the broker acked. Returns false once it is too old.
  bool retry(int seq) {
    final unacked = _inFlight.remove(seq);
    final batch = unacked ?? _recent.remove(seq);
    if (batch == null) return false;
    if (unacked == null) sent -= batch.signals.length;
    for (final signal in batch.signals.reversed) {
      _pending.addFirst(signal);
    }
    return true;
  }

  /// A dropped connection loses every unacked batch, so all go back in order.
  void retryInFlight() {
    final seqs = _inFlight.keys.toList()..sort();
    for (final seq in seqs.reversed) {
      retry(seq);
    }
  }
}
