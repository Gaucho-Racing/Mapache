import 'package:material_ui/material_ui.dart';

abstract final class Motion {
  static const fast = Duration(milliseconds: 200);
  static const normal = Duration(milliseconds: 280);

  /// Progress updates arrive about once a second, so a bar glides for about
  /// as long as it waits for the next one.
  static const progress = Duration(milliseconds: 900);

  static const curve = Curves.easeOutCubic;

  static Duration of(BuildContext context, Duration duration) =>
      MediaQuery.maybeDisableAnimationsOf(context) ?? false ? Duration.zero : duration;
}

/// Cross-fades to a new child when [id] changes, sliding it up a little,
/// and eases any change in size.
class Swap extends StatelessWidget {
  const Swap({super.key, this.id, required this.child, this.alignment = AlignmentDirectional.centerEnd});

  /// What makes two children different. Defaults to the child's type, so a
  /// child that only updates in place does not animate.
  final Object? id;
  final Widget? child;
  final AlignmentGeometry alignment;

  static const _empty = ValueKey<Object>(#empty);

  @override
  Widget build(BuildContext context) {
    final duration = Motion.of(context, Motion.normal);
    final child = this.child;
    return AnimatedSize(
      duration: duration,
      curve: Motion.curve,
      alignment: alignment,
      child: AnimatedSwitcher(
        duration: duration,
        switchInCurve: Motion.curve,
        switchOutCurve: Curves.easeInCubic,
        layoutBuilder: (current, previous) =>
            Stack(alignment: alignment, clipBehavior: Clip.none, children: [...previous, ?current]),
        transitionBuilder: (child, animation) => FadeTransition(
          opacity: animation,
          child: SlideTransition(
            position: Tween(begin: const Offset(0, 0.35), end: Offset.zero).animate(animation),
            child: child,
          ),
        ),
        child: child == null
            ? const SizedBox.shrink(key: _empty)
            : KeyedSubtree(key: ValueKey<Object>(id ?? child.runtimeType), child: child),
      ),
    );
  }
}

/// Grows open and fades in when [child] arrives, and fades and collapses
/// when it goes away, so the content around it moves instead of jumping.
class Reveal extends StatefulWidget {
  const Reveal({super.key, required this.child});

  final Widget? child;

  @override
  State<Reveal> createState() => _RevealState();
}

class _RevealState extends State<Reveal> with SingleTickerProviderStateMixin {
  late final AnimationController _controller = AnimationController(vsync: this, value: widget.child == null ? 0 : 1)
    ..addStatusListener(_onStatus);
  late Widget? _shown = widget.child;

  void _onStatus(AnimationStatus status) {
    if (status.isDismissed && mounted) setState(() => _shown = null);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _controller.duration = Motion.of(context, Motion.normal);
  }

  @override
  void didUpdateWidget(Reveal oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.child case final child?) {
      _shown = child;
      _controller.forward();
    } else {
      _controller.reverse();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final shown = _shown;
    if (shown == null) return const SizedBox.shrink();
    return Revealing(animation: _controller, child: shown);
  }
}

/// A column whose keyed children reveal as they arrive and collapse as they
/// leave, each where it sits. Children without a key are matched by
/// position, so they never animate.
class RevealColumn extends StatefulWidget {
  const RevealColumn({super.key, required this.children});

  final List<Widget> children;

  @override
  State<RevealColumn> createState() => _RevealColumnState();
}

class _Entry {
  _Entry(this.key, this.child, this.controller);

  final Key key;
  Widget child;
  final AnimationController controller;
  bool leaving = false;
}

class _RevealColumnState extends State<RevealColumn> with TickerProviderStateMixin {
  late List<_Entry> _entries = [for (final (i, c) in widget.children.indexed) _entry(_keyOf(c, i), c, 1)];
  Duration _duration = Motion.normal;

  Key _keyOf(Widget child, int index) => child.key ?? ValueKey<Object>((#position, index));

  _Entry _entry(Key key, Widget child, double value) =>
      _Entry(key, child, AnimationController(vsync: this, value: value, duration: _duration));

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _duration = Motion.of(context, Motion.normal);
    for (final e in _entries) {
      e.controller.duration = _duration;
    }
  }

  @override
  void didUpdateWidget(RevealColumn oldWidget) {
    super.didUpdateWidget(oldWidget);
    final incoming = {for (final (i, c) in widget.children.indexed) _keyOf(c, i): c};
    final positions = {for (final (i, e) in _entries.indexed) e.key: i};
    final merged = <_Entry>[];
    var cursor = 0;

    void keepLeavingUntil(int end) {
      for (; cursor < end; cursor++) {
        final e = _entries[cursor];
        if (incoming.containsKey(e.key)) continue;
        _leave(e);
        merged.add(e);
      }
    }

    for (final MapEntry(:key, value: child) in incoming.entries) {
      final at = positions[key];
      if (at == null) {
        merged.add(_entry(key, child, 0)..controller.forward());
        continue;
      }
      if (at >= cursor) {
        keepLeavingUntil(at);
        cursor = at + 1;
      }
      final e = _entries[at]..child = child;
      if (e.leaving) {
        e.leaving = false;
        e.controller.forward();
      }
      merged.add(e);
    }
    keepLeavingUntil(_entries.length);
    _entries = merged;
  }

  void _leave(_Entry e) {
    if (e.leaving) return;
    e.leaving = true;
    e.controller.reverse().then((_) {
      if (!mounted || !e.leaving) return;
      setState(() => _entries.remove(e));
      e.controller.dispose();
    });
  }

  @override
  void dispose() {
    for (final e in _entries) {
      e.controller.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      for (final e in _entries)
        KeyedSubtree(
          key: e.key,
          child: Revealing(animation: e.controller, child: e.child),
        ),
    ],
  );
}

/// Height and opacity driven by [animation]; the fade finishes before the
/// height does, so collapsing content never shows half-clipped text.
class Revealing extends StatelessWidget {
  const Revealing({super.key, required this.animation, required this.child});

  final Animation<double> animation;
  final Widget child;

  @override
  Widget build(BuildContext context) => FadeTransition(
    opacity: CurvedAnimation(
      parent: animation,
      curve: const Interval(0.3, 1, curve: Curves.easeOut),
    ),
    child: SizeTransition(
      sizeFactor: CurvedAnimation(parent: animation, curve: Motion.curve, reverseCurve: Motion.curve.flipped),
      alignment: Alignment.topCenter,
      child: child,
    ),
  );
}

/// A bar that glides to each new value instead of jumping.
class AnimatedBar extends StatelessWidget {
  const AnimatedBar({super.key, required this.value, required this.color, required this.track, this.height = 4});

  /// From 0 to 1, or null to show indeterminate activity.
  final double? value;
  final Color color;
  final Color track;
  final double height;

  @override
  Widget build(BuildContext context) {
    final radius = BorderRadius.circular(height / 2);
    final value = this.value;
    return ClipRRect(
      borderRadius: radius,
      child: SizedBox(
        height: height,
        child: value == null
            ? LinearProgressIndicator(value: null, minHeight: height, backgroundColor: track, color: color)
            : ColoredBox(
                color: track,
                child: TweenAnimationBuilder<double>(
                  tween: Tween(end: value.clamp(0, 1).toDouble()),
                  duration: Motion.of(context, Motion.progress),
                  curve: Curves.easeOut,
                  builder: (context, v, _) => FractionallySizedBox(
                    alignment: AlignmentDirectional.centerStart,
                    widthFactor: v,
                    child: DecoratedBox(
                      decoration: BoxDecoration(color: color, borderRadius: radius),
                    ),
                  ),
                ),
              ),
      ),
    );
  }
}
