import 'dart:async';

import '../telemetry/signal.dart';
import 'board_clock.dart';
import 'obd_board.dart';
import 'obd_plan.dart';
import 'obd_poller.dart';

enum ObdPhase { loading, nothingToAsk, connecting, noObdBoard, findingCar, live }

class ObdStatus {
  const ObdStatus({required this.phase, this.asked = 0, this.answered = 0, this.rate = 0, this.error});

  final ObdPhase phase;

  /// How many requests the board repeats, and how many the car has answered.
  final int asked;
  final int answered;

  /// Answers a second.
  final int rate;
  final String? error;
}

/// Reads a car through its diagnostic port while recording. Best effort: the
/// recording never waits for it or stops because of it.
class ObdSource {
  ObdSource({required this.url, required this.loadPlan, required this.onReadings, required this.onStatus});

  static const _flushEvery = Duration(milliseconds: 250);
  static const _planRetry = Duration(seconds: 10);

  final Uri url;
  final Future<ObdPlan> Function() loadPlan;

  /// Answers to upload, and the same answers decoded to show.
  final void Function(List<CanFrame> frames, List<Signal> decoded) onReadings;
  final void Function() onStatus;

  ObdBoard? _board;
  ObdPoller? _poller;
  var _clock = BoardClock();
  bool _connected = false;
  bool _closed = false;
  Timer? _planTimer;
  Timer? _ticker;
  Timer? _flusher;
  var _frames = <CanFrame>[];
  final _decoded = <String, Signal>{};

  ObdStatus status = const ObdStatus(phase: ObdPhase.loading);

  void start() => unawaited(_load());

  Future<void> close() async {
    _closed = true;
    _planTimer?.cancel();
    _ticker?.cancel();
    _flusher?.cancel();
    _flush();
    await _board?.close();
  }

  Future<void> _load() async {
    final ObdPlan plan;
    try {
      plan = await loadPlan();
    } on Exception catch (e) {
      if (_closed) return;
      _set(ObdStatus(phase: ObdPhase.loading, error: '$e'));
      _planTimer = Timer(_planRetry, () => unawaited(_load()));
      return;
    }
    if (_closed) return;
    if (plan.requests.isEmpty) {
      _set(const ObdStatus(phase: ObdPhase.nothingToAsk));
      return;
    }
    final board = _board = ObdBoard(
      url: url,
      onLine: _onLine,
      onConnected: () {
        _connected = true;
        _clock = BoardClock();
        _poller!.connected();
        _refresh();
      },
      onDisconnected: () {
        _connected = false;
        _refresh();
      },
    );
    _poller = ObdPoller(requests: plan.requests, send: board.send, onAnswer: _onAnswer);
    _ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (_connected) _poller!.tick();
      _refresh();
    });
    _flusher = Timer.periodic(_flushEvery, (_) => _flush());
    _refresh();
    board.start();
  }

  int _now() => DateTime.now().microsecondsSinceEpoch;

  /// The board also sends its own GPS and motion, which the phone records
  /// itself; here they only keep the two clocks together.
  void _onLine(String line) {
    if (line.startsWith('G,') || line.startsWith('I,')) {
      final end = line.indexOf(',', 2);
      final stamp = end < 0 ? null : int.tryParse(line.substring(2, end));
      if (stamp != null) _clock.convert(stamp, _now());
      return;
    }
    _poller!.line(line);
  }

  void _onAnswer(ObdRequest request, List<int> answer, int boardMicros) {
    final ts = _clock.convert(boardMicros, _now());
    _frames.add(
      CanFrame(ts: ts, id: request.messageId, extended: request.extended, bus: request.bus, data: answer, isotp: true),
    );
    for (final signal in request.decode(answer, ts)) {
      _decoded[signal.name] = signal;
    }
  }

  void _flush() {
    if (_frames.isEmpty) return;
    final frames = _frames;
    _frames = [];
    final decoded = _decoded.values.toList();
    _decoded.clear();
    onReadings(frames, decoded);
  }

  void _refresh() {
    final poller = _poller!;
    _set(
      ObdStatus(
        phase: switch (poller.car) {
          _ when !_connected => ObdPhase.connecting,
          null => ObdPhase.noObdBoard,
          CarState.answering => ObdPhase.live,
          CarState.waiting || CarState.searching => ObdPhase.findingCar,
        },
        asked: poller.askedCount,
        answered: poller.answeredCount,
        rate: _connected ? poller.rate : 0,
      ),
    );
  }

  void _set(ObdStatus next) {
    if (_closed) return;
    status = next;
    onStatus();
  }
}
