import 'package:flutter_test/flutter_test.dart';
import 'package:mapache_mobile/telemetry/outbox.dart';
import 'package:mapache_mobile/telemetry/signal.dart';
import 'package:mapache_mobile/telemetry/upload_queue.dart';
import 'package:sqflite_common_ffi/sqflite_ffi.dart';

const scope = (deviceId: 'ent_phone', vehicleId: 'veh_car');
const other = (deviceId: 'ent_phone', vehicleId: 'veh_other');

List<Signal> readings(int from, int count) => [
  for (var i = from; i < from + count; i++) Signal('phone.gps.speed', i, 1),
];

/// Outbox work is serialized, so an empty add resolves once earlier writes
/// and refills have.
Future<void> settle(UploadQueue q) => q.add(const []);

Future<List<int>> drain(UploadQueue q, {int max = 1000}) async {
  final out = <int>[];
  while (true) {
    await settle(q);
    var b = q.take(max: max);
    if (b == null) {
      await settle(q);
      b = q.take(max: max);
    }
    if (b == null) return out;
    out.addAll(b.signals.map((s) => s.ts));
  }
}

void main() {
  late Database db;
  late Outbox outbox;

  setUpAll(sqfliteFfiInit);

  setUp(() async {
    db = await databaseFactoryFfi.openDatabase(
      inMemoryDatabasePath,
      options: OpenDatabaseOptions(version: 1, onCreate: Outbox.create),
    );
    outbox = Outbox(db);
  });

  tearDown(() => db.close());

  Future<UploadQueue> openQueue({Scope s = scope, int window = 20000, int recentLimit = 64}) async {
    final q = UploadQueue(outbox: outbox, scope: s, window: window, recentLimit: recentLimit);
    await q.open();
    return q;
  }

  test('batches are capped and acks count readings as sent', () async {
    final q = await openQueue();
    await q.add(readings(0, 5));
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

  test('a dropped connection puts every unacked batch back in order', () async {
    final q = await openQueue();
    await q.add(readings(0, 6));
    final a = q.take(max: 2)!;
    q.take(max: 2);
    q.take(max: 2);
    q.acknowledge(a.seq);
    await q.add(readings(6, 2));
    q.retryInFlight();
    expect(await drain(q), [2, 3, 4, 5, 6, 7]);
  });

  test('a batch ingest dropped after the broker acked is resent and uncounted', () async {
    final q = await openQueue();
    await q.add(readings(0, 4));
    final a = q.take(max: 4)!;
    q.acknowledge(a.seq);
    expect(q.retry(a.seq), isTrue);
    expect(q.sent, 0);
    expect(q.queued, 4);
    expect(q.retry(a.seq), isFalse);
  });

  test('unacked readings survive a restart and acked ones do not', () async {
    final first = await openQueue();
    await first.add(readings(0, 5));
    final a = first.take(max: 2)!;
    first.take(max: 2);
    first.acknowledge(a.seq);
    await first.close();

    final second = await openQueue();
    expect(second.queued, 3);
    expect(await drain(second), [2, 3, 4]);
  });

  test('acked readings leave the disk once they age out of the recent set', () async {
    final q = await openQueue(recentLimit: 1);
    await q.add(readings(0, 3));
    final seqs = [for (var i = 0; i < 3; i++) q.take(max: 1)!.seq];
    seqs.forEach(q.acknowledge);
    await settle(q);
    expect(await outbox.count(scope), 1);
    expect(q.retry(seqs.first), isFalse);
    expect(q.queued, 0);
  });

  test('a backlog bigger than the memory window is sent in full', () async {
    final q = await openQueue(window: 4);
    await q.add(readings(0, 3));
    await q.add(readings(3, 7));
    expect(q.queued, 10);
    expect(await drain(q, max: 3), List.generate(10, (i) => i));
  });

  test('scopes are kept apart', () async {
    final a = await openQueue();
    final b = await openQueue(s: other);
    await a.add(readings(0, 2));
    await b.add(readings(10, 3));
    expect(await outbox.pending(), {scope: 2, other: 3});
    expect(await drain(a), [0, 1]);
  });

  test('the oldest readings are dropped past the cap', () async {
    outbox = Outbox(db, maxRows: 3);
    final q = UploadQueue(outbox: outbox, scope: scope, trimEvery: 1);
    await q.open();
    await q.add(readings(0, 5));
    expect(q.dropped, 2);
    expect(await outbox.count(scope), 3);
  });
}
