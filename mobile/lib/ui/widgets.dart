import 'package:material_ui/material_ui.dart';

import 'theme.dart';

class Panel extends StatelessWidget {
  const Panel({super.key, required this.title, this.trailing, required this.child});

  final String title;
  final Widget? trailing;
  final Widget child;

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(child: Text(title, style: Theme.of(context).textTheme.titleSmall)),
              ?trailing,
            ],
          ),
          const SizedBox(height: 12),
          child,
        ],
      ),
    ),
  );
}

enum Tone { good, warning, critical, muted }

class StatusLabel extends StatelessWidget {
  const StatusLabel({super.key, required this.tone, required this.label, required this.icon});

  final Tone tone;
  final String label;
  final IconData icon;

  Color get _color => switch (tone) {
    Tone.good => Palette.good,
    Tone.warning => Palette.warning,
    Tone.critical => Palette.critical,
    Tone.muted => Palette.muted,
  };

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      Icon(icon, size: 16, color: _color),
      const SizedBox(width: 6),
      Text(label, style: TextStyle(color: Palette.foreground, fontSize: 13)),
    ],
  );
}

class Message extends StatelessWidget {
  const Message(this.text, {super.key, this.tone = Tone.critical, this.action});

  final String text;
  final Tone tone;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final color = tone == Tone.critical ? Palette.critical : (tone == Tone.warning ? Palette.warning : Palette.muted);
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.3)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(text, style: const TextStyle(fontSize: 13)),
          if (action != null) ...[const SizedBox(height: 8), action!],
        ],
      ),
    );
  }
}

class Centered extends StatelessWidget {
  const Centered({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(padding: const EdgeInsets.all(24), child: child),
  );
}

class Loading extends StatelessWidget {
  const Loading({super.key});

  @override
  Widget build(BuildContext context) => const Center(child: CircularProgressIndicator());
}
