import 'package:flutter_test/flutter_test.dart';
import 'package:mapache_mobile/telemetry/signal.dart';
import 'package:mapache_mobile/telemetry/upload_queue.dart';

List<Signal> readings(int from, int count) => [
  for (var i = from; i < from + count; i++) Signal('phone.gps.speed', i, 1),
];

List<int> order(UploadQueue q) {
  final out = <int>[];
  for (Batch? b = q.take(max: 1000); b != null; b = q.take(max: 1000)) {
    out.addAll(b.signals.map((s) => s.ts));
  }
  return out;
}

void main() {
  test('batches are capped and acks count readings as sent', () {
    final q = UploadQueue()..add(readings(0, 5));
    final a = q.take(max: 3)!;
    final b = q.take(max: 3)!;
    expect(a.signals, hasLength(3));
    expect(b.signals, hasLength(2));
    expect(q.take(), isNull);
    expect(q.queued, 5);
    q.acknowledge(a.seq);
    expect(q.sent, 3);
    expect(q.queued, 2);
  });

  test('a dropped connection puts every unacked batch back in order', () {
    final q = UploadQueue()..add(readings(0, 6));
    final a = q.take(max: 2)!;
    q.take(max: 2);
    q.take(max: 2);
    q.acknowledge(a.seq);
    q.add(readings(6, 2));
    q.retryInFlight();
    expect(order(q), [2, 3, 4, 5, 6, 7]);
  });

  test('a batch ingest dropped after the broker acked is resent and uncounted', () {
    final q = UploadQueue()..add(readings(0, 4));
    final a = q.take(max: 4)!;
    q.acknowledge(a.seq);
    expect(q.sent, 4);
    expect(q.retry(a.seq), isTrue);
    expect(q.sent, 0);
    expect(q.queued, 4);
    expect(q.retry(a.seq), isFalse);
  });

  test('old acked batches can no longer be retried', () {
    final q = UploadQueue(recentLimit: 2)..add(readings(0, 3));
    final seqs = [for (var i = 0; i < 3; i++) q.take(max: 1)!.seq];
    seqs.forEach(q.acknowledge);
    expect(q.retry(seqs.first), isFalse);
    expect(q.retry(seqs.last), isTrue);
  });

  test('the oldest readings are dropped past the cap', () {
    final q = UploadQueue(maxQueued: 3)..add(readings(0, 5));
    expect(q.dropped, 2);
    expect(order(q), [2, 3, 4]);
  });
}
