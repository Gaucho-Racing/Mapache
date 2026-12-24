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
  _HeroWordmark mark(BuildContext context) => (context.widget as Hero).child as _HeroWordmark;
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
  child: _HeroWordmark(size: size, color: color),
);

/// A screen with the Mapache header. Without a title the header is just the
/// wordmark; with one, the wordmark shrinks to sit above the title.
class MapachePage extends StatelessWidget {
  const MapachePage({super.key, this.title, this.trailing, required this.child});

  final String? title;
  final Widget? trailing;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final canPop = ModalRoute.of(context)?.impliesAppBarDismissal ?? false;
    final header = title == null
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
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            header,
            Expanded(child: child),
          ],
        ),
      ),
    );
  }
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
  const TabNavigator({super.key, required this.navigatorKey, required this.root});

  final GlobalKey<NavigatorState> navigatorKey;
  final Widget root;

  @override
  State<TabNavigator> createState() => _TabNavigatorState();
}

class _TabNavigatorState extends State<TabNavigator> {
  final _heroes = HeroController();

  @override
  void dispose() {
    _heroes.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Navigator(
    key: widget.navigatorKey,
    observers: [_heroes],
    onGenerateRoute: (settings) => MaterialPageRoute<void>(settings: settings, builder: (_) => widget.root),
  );
}
