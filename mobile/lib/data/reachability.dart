import 'dart:async';

/// Whether Mapache answered the last time anything tried to reach it. Every
/// request reports here, so the app learns it is offline from real traffic as
/// well as from the network monitor's own checks.
class Reachability {
  final _changes = StreamController<bool>.broadcast(sync: true);
  bool? _reachable;

  bool? get reachable => _reachable;
  Stream<bool> get changes => _changes.stream;

  void report(bool reachable) {
    if (_reachable == reachable) return;
    _reachable = reachable;
    _changes.add(reachable);
  }
}
