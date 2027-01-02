import 'dart:math';

/// Puts the board's clock, microseconds since power-up in 32 bits, on the
/// phone's. A line never arrives before it was sent, so the one that took the
/// least time over a few seconds is the best measure of how far apart the two
/// are, and starting over that often follows drift and clock changes.
class BoardClock {
  static const _window = 10 * 1000 * 1000;

  int? _newest;
  int? _previous;
  int? _current;
  int _windowStart = 0;

  /// The phone time, in Unix microseconds, of a line stamped [stamp] that
  /// arrived at [now].
  int convert(int stamp, int now) {
    final newest = _newest;
    final at = newest == null ? stamp : newest + (stamp - newest).toSigned(32);
    if (newest == null || at > newest) _newest = at;

    if (_current == null || now - _windowStart > _window || now < _windowStart) {
      _previous = _current;
      _current = now - at;
      _windowStart = now;
    }
    _current = min(_current!, now - at);
    return at + min(_current!, _previous ?? _current!);
  }
}
