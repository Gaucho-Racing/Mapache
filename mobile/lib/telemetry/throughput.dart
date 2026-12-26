import 'dart:collection';
import 'dart:math';

/// Amounts over a sliding window, read back as a rate per second.
class RateMeter {
  RateMeter({this.window = const Duration(seconds: 10)});

  final Duration window;
  final _samples = ListQueue<(DateTime, int)>();
  int _sum = 0;

  int total = 0;

  void add(int amount) {
    if (amount <= 0) return;
    final now = DateTime.now();
    _samples.add((now, amount));
    _sum += amount;
    total += amount;
    _trim(now);
  }

  double get perSecond {
    final now = DateTime.now();
    _trim(now);
    if (_samples.isEmpty) return 0;
    final span = min(window.inMilliseconds, max(1000, now.difference(_samples.first.$1).inMilliseconds));
    return _sum * 1000 / span;
  }

  void _trim(DateTime now) {
    final cutoff = now.subtract(window);
    while (_samples.isNotEmpty && _samples.first.$1.isBefore(cutoff)) {
      _sum -= _samples.removeFirst().$2;
    }
  }

  /// How long [remaining] takes at the current rate, or null when nothing is moving.
  Duration? eta(int remaining) {
    final rate = perSecond;
    if (remaining <= 0) return Duration.zero;
    if (rate <= 0) return null;
    return Duration(milliseconds: (remaining / rate * 1000).round());
  }
}

/// A file video is uploading right now.
typedef VideoFileProgress = ({String videoId, int? seq, int sent, int total});

/// How fast everything is leaving the phone, shared by the recorder, the
/// backlog and video uploads. Read on a timer rather than watched, since it
/// changes many times a second.
class UploadMeters {
  final signals = RateMeter();
  final signalBytes = RateMeter();
  final videoBytes = RateMeter();

  /// Files uploading right now, by video and segment.
  final videoFiles = <String, VideoFileProgress>{};

  /// Bytes of the files uploading now that have already gone.
  int get videoInFlight => videoFiles.values.fold(0, (n, f) => n + f.sent);

  List<VideoFileProgress> videoFilesOf(String videoId) => [
    for (final f in videoFiles.values)
      if (f.videoId == videoId) f,
  ]..sort((a, b) => (a.seq ?? -1).compareTo(b.seq ?? -1));

  void signalsSent(int count, int bytes) {
    signals.add(count);
    signalBytes.add(bytes);
  }
}
