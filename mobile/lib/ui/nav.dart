import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'theme.dart';

const _wordmarkTag = 'mapache-wordmark';

class _HeroWordmark extends StatelessWidget {
  const _HeroWordmark({required this.size, required this.color});

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      Image.asset('assets/images/mapache.png', height: size),
      SizedBox(width: size * 0.36),
      Text(
        'Mapache',
        style: display(size: size, color: color),
      ),
    ],
  );
}

/// The wordmark keeps its proportions in flight, so scaling the destination
/// into the tweened rect reads as the title shrinking or growing; only the
/// color needs lerping.
Widget _wordmarkFlight(
  BuildContext flightContext,
  Animation<double> animation,
  HeroFlightDirection direction,
  BuildContext fromHeroContext,
  BuildContext toHeroContext,
) {
  _WordmarkAnchor mark(BuildContext context) => (context.widget as Hero).child as _WordmarkAnchor;
  final from = mark(fromHeroContext);
  final to = mark(toHeroContext);
  final (start, end) = direction == HeroFlightDirection.push ? (from, to) : (to, from);
  return AnimatedBuilder(
    animation: animation,
    builder: (_, _) => Material(
      type: MaterialType.transparency,
      child: FittedBox(
        fit: BoxFit.contain,
        alignment: Alignment.centerLeft,
        child: _HeroWordmark(size: end.size, color: Color.lerp(start.color, end.color, animation.value)!),
      ),
    ),
  );
}

Widget _wordmark({required double size, required Color color}) => Hero(
  tag: _wordmarkTag,
  flightShuttleBuilder: _wordmarkFlight,
  child: _WordmarkAnchor(size: size, color: color),
);

/// The wordmarks on screen in one tab, so a tab switch can fly the visible
/// one into the other tab's, which a route hero cannot do.
class WordmarkRegistry {
  final _anchors = <_WordmarkAnchorState>{};

  _WordmarkAnchorState? get _current => _anchors.where((a) => a.mounted && a.isCurrent).lastOrNull;
}

class _WordmarkScope extends InheritedWidget {
  const _WordmarkScope({required this.registry, required super.child});

  final WordmarkRegistry registry;

  @override
  bool updateShouldNotify(_WordmarkScope old) => registry != old.registry;
}

class _WordmarkAnchor extends StatefulWidget {
  const _WordmarkAnchor({required this.size, required this.color});

  final double size;
  final Color color;

  @override
  State<_WordmarkAnchor> createState() => _WordmarkAnchorState();
}

class _WordmarkAnchorState extends State<_WordmarkAnchor> {
  WordmarkRegistry? _registry;
  ModalRoute<Object?>? _route;
  bool _hidden = false;

  bool get isCurrent => _route?.isCurrent ?? true;

  set hidden(bool value) {
    if (mounted && value != _hidden) setState(() => _hidden = value);
  }

  Rect? get rect {
    final box = context.findRenderObject() as RenderBox?;
    if (box == null || !box.attached || !box.hasSize) return null;
    return box.localToGlobal(Offset.zero) & box.size;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _route = ModalRoute.of(context);
    final registry = context.dependOnInheritedWidgetOfExactType<_WordmarkScope>()?.registry;
    if (registry != _registry) {
      _registry?._anchors.remove(this);
      _registry = registry?.._anchors.add(this);
    }
  }

  @override
  void dispose() {
    _registry?._anchors.remove(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Opacity(
    opacity: _hidden ? 0 : 1,
    child: _HeroWordmark(size: widget.size, color: widget.color),
  );
}

/// Flies the wordmark from one tab's header to another's in the root overlay.
class WordmarkFlight {
  WordmarkFlight(TickerProvider vsync)
    : _controller = AnimationController(vsync: vsync, duration: const Duration(milliseconds: 320));

  final AnimationController _controller;
  OverlayEntry? _entry;
  final _hidden = <_WordmarkAnchorState>[];
  int _flight = 0;

  void fly(BuildContext context, {required WordmarkRegistry from, required WordmarkRegistry to}) {
    _finish();
    final source = from._current;
    final target = to._current;
    final begin = source?.rect;
    final end = target?.rect;
    if (source == null || target == null || begin == null || end == null) return;
    final flight = ++_flight;
    final curve = CurvedAnimation(parent: _controller, curve: Curves.easeInOutCubic);
    final rects = RectTween(begin: begin, end: end);
    final colors = ColorTween(begin: source.widget.color, end: target.widget.color);
    _entry = OverlayEntry(
      builder: (_) => AnimatedBuilder(
        animation: curve,
        builder: (_, _) => Positioned.fromRect(
          rect: rects.evaluate(curve)!,
          child: IgnorePointer(
            child: Material(
              type: MaterialType.transparency,
              child: FittedBox(
                fit: BoxFit.contain,
                alignment: Alignment.centerLeft,
                child: _HeroWordmark(size: target.widget.size, color: colors.evaluate(curve)!),
              ),
            ),
          ),
        ),
      ),
    );
    for (final anchor in [source, target]) {
      anchor.hidden = true;
      _hidden.add(anchor);
    }
    Overlay.of(context, rootOverlay: true).insert(_entry!);
    _controller.forward(from: 0).whenCompleteOrCancel(() {
      if (flight == _flight) _finish();
    });
  }

  void _finish() {
    _controller.stop();
    _entry?.remove();
    _entry = null;
    for (final anchor in _hidden) {
      anchor.hidden = false;
    }
    _hidden.clear();
  }

  void dispose() {
    _finish();
    _controller.dispose();
  }
}

enum StripSide { left, right }

/// On the iPhone Duo, folded or open, iOS moves the status bar into a strip
/// down one side and reports it as a safe-area inset on that side only, where
/// a landscape phone insets both sides equally.
StripSide? stripSide(EdgeInsets viewPadding) {
  const strip = 44.0;
  const edge = 24.0;
  if (viewPadding.right >= strip && viewPadding.left < edge) return StripSide.right;
  if (viewPadding.left >= strip && viewPadding.right < edge) return StripSide.left;
  return null;
}

/// Set by the shell while its navigation lives in the side strip, as on the
/// iPhone Duo or any phone in landscape, which then also carries the Back
/// button.
class SideStrip extends InheritedWidget {
  const SideStrip({super.key, required this.active, required super.child});

  final bool active;

  static bool of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<SideStrip>()?.active ?? false;

  @override
  bool updateShouldNotify(SideStrip oldWidget) => active != oldWidget.active;
}

/// A screen with the Mapache header. Without a title the header is just the
/// wordmark; with one, the wordmark shrinks to sit above the title.
class MapachePage extends StatelessWidget {
  const MapachePage({super.key, this.title, this.trailing, this.maxWidth = Layout.page, required this.child});

  final String? title;
  final Widget? trailing;
  final double maxWidth;
  final Widget child;

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      bottom: false,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final gutter = math.max(0.0, (constraints.maxWidth - maxWidth) / 2);
          return PageFrame(
            gutter: gutter,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Padding(
                  padding: EdgeInsets.symmetric(horizontal: gutter),
                  child: _header(context),
                ),
                Expanded(child: child),
              ],
            ),
          );
        },
      ),
    ),
  );

  Widget _header(BuildContext context) {
    final canPop = !SideStrip.of(context) && (ModalRoute.of(context)?.impliesAppBarDismissal ?? false);
    return title == null
        ? SizedBox(
            height: 64,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 20),
              child: Row(
                children: [
                  _wordmark(size: 28, color: Palette.foreground),
                  const Spacer(),
                  ?trailing,
                ],
              ),
            ),
          )
        : Padding(
            padding: EdgeInsets.fromLTRB(20, canPop ? 0 : 16, 20, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (canPop)
                  SizedBox(
                    height: 44,
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: _BackButton(onTap: () => Navigator.of(context).maybePop()),
                    ),
                  ),
                _wordmark(size: 14, color: Palette.mutedForeground),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        title!,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 28, fontWeight: FontWeight.w600, letterSpacing: -0.6),
                      ),
                    ),
                    ?trailing,
                  ],
                ),
              ],
            ),
          );
  }
}

/// The space on each side of the enclosing [MapachePage]'s content column once
/// the screen is wider than the page allows.
class PageFrame extends InheritedWidget {
  const PageFrame({super.key, required this.gutter, required super.child});

  final double gutter;

  static PageFrame? maybeOf(BuildContext context) => context.dependOnInheritedWidgetOfExactType<PageFrame>();

  @override
  bool updateShouldNotify(PageFrame oldWidget) => gutter != oldWidget.gutter;
}

/// [base] widened by the page gutter, so a scroll view can span the whole
/// screen while its content stays in the page column, and lifted clear of the
/// home indicator when no tab bar sits below it.
EdgeInsets pagePadding(BuildContext context, EdgeInsets base) {
  final gutter = PageFrame.maybeOf(context)?.gutter ?? 0;
  return base.copyWith(
    left: base.left + gutter,
    right: base.right + gutter,
    bottom: base.bottom + MediaQuery.paddingOf(context).bottom,
  );
}

class _BackButton extends StatelessWidget {
  const _BackButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    borderRadius: BorderRadius.circular(Radii.md),
    child: const Padding(
      padding: EdgeInsets.fromLTRB(0, 6, 10, 6),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.chevron_left, size: 22, color: Palette.mutedForeground),
          Text('Back', style: TextStyle(fontSize: 14, color: Palette.mutedForeground)),
        ],
      ),
    ),
  );
}

void openPage(BuildContext context, {required String title, required Widget child}) => Navigator.of(context).push(
  MaterialPageRoute<void>(
    builder: (_) => MapachePage(title: title, child: child),
  ),
);

/// A navigator per tab, with its own hero controller so the wordmark can fly
/// between the tab's pages.
class TabNavigator extends StatefulWidget {
  const TabNavigator({
    super.key,
    required this.navigatorKey,
    required this.wordmarks,
    required this.canPop,
    required this.root,
  });

  final GlobalKey<NavigatorState> navigatorKey;
  final WordmarkRegistry wordmarks;

  /// Whether the tab has a page to go back from, for a Back button drawn
  /// outside the navigator.
  final ValueNotifier<bool> canPop;
  final Widget root;

  @override
  State<TabNavigator> createState() => _TabNavigatorState();
}

class _TabNavigatorState extends State<TabNavigator> {
  final _heroes = HeroController();
  late final _depth = _DepthObserver(widget.canPop);

  @override
  void dispose() {
    _heroes.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => _WordmarkScope(
    registry: widget.wordmarks,
    child: Navigator(
      key: widget.navigatorKey,
      observers: [_heroes, _depth],
      onGenerateRoute: (settings) => MaterialPageRoute<void>(settings: settings, builder: (_) => widget.root),
    ),
  );
}

class _DepthObserver extends NavigatorObserver {
  _DepthObserver(this.canPop);

  final ValueNotifier<bool> canPop;

  void _update() {
    final nav = navigator;
    if (nav == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (nav.mounted) canPop.value = nav.canPop();
    });
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) => _update();

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) => _update();

  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) => _update();

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) => _update();
}
