import 'package:material_ui/material_ui.dart';

import 'motion.dart';
import 'theme.dart';

/// The logo and "Mapache" wordmark from the web header.
class Wordmark extends StatelessWidget {
  const Wordmark({super.key, this.height = 28});

  final double height;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      Image.asset('assets/images/mapache.png', height: height),
      SizedBox(width: height * 0.36),
      Text('Mapache', style: display(size: height)),
    ],
  );
}

enum BtnVariant { primary, outline, destructive, brand, ghost }

enum BtnSize { sm, md, lg }

/// The web `Button`: primary is the light foreground fill, outline sits on the
/// input fill, destructive is critical, and brand is the GR gradient used only
/// in the sign-in flow.
class Btn extends StatelessWidget {
  const Btn({
    super.key,
    required this.label,
    required this.onPressed,
    this.variant = BtnVariant.primary,
    this.size = BtnSize.md,
    this.leading,
    this.trailing,
    this.busy = false,
    this.expand = false,
  });

  final String label;
  final VoidCallback? onPressed;
  final BtnVariant variant;
  final BtnSize size;
  final IconData? leading;
  final IconData? trailing;
  final bool busy;
  final bool expand;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null && !busy;
    final height = switch (size) {
      BtnSize.sm => 32.0,
      BtnSize.md => 36.0,
      BtnSize.lg => 40.0,
    };
    final (Color? fill, Color text, Border? border) = switch (variant) {
      BtnVariant.primary => (Palette.foreground, Palette.background, null),
      BtnVariant.outline => (Palette.inputFill, Palette.foreground, Border.all(color: Palette.borderStrong)),
      BtnVariant.destructive => (Palette.critical.withValues(alpha: 0.6), Colors.white, null),
      BtnVariant.brand => (null, Colors.white, null),
      BtnVariant.ghost => (null, Palette.foreground, null),
    };
    final content = Row(
      mainAxisSize: expand ? MainAxisSize.max : MainAxisSize.min,
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        if (busy)
          Padding(
            padding: const EdgeInsets.only(right: 8),
            child: SizedBox.square(dimension: 14, child: CircularProgressIndicator(strokeWidth: 2, color: text)),
          )
        else if (leading != null)
          Padding(
            padding: const EdgeInsets.only(right: 8),
            child: Icon(leading, size: 16, color: text),
          ),
        Text(
          label,
          style: TextStyle(fontFamily: 'Inter', fontSize: 14, fontWeight: FontWeight.w500, color: text),
        ),
        if (trailing != null && !busy)
          Padding(
            padding: const EdgeInsets.only(left: 8),
            child: Icon(trailing, size: 16, color: text),
          ),
      ],
    );
    final radius = BorderRadius.circular(Radii.md);
    return Opacity(
      opacity: enabled ? 1 : 0.5,
      child: Container(
        height: height,
        decoration: BoxDecoration(
          color: fill,
          border: border,
          borderRadius: radius,
          gradient: variant == BtnVariant.brand
              ? const LinearGradient(colors: [Palette.grPurple, Palette.grPink])
              : null,
        ),
        child: Material(
          type: MaterialType.transparency,
          child: InkWell(
            borderRadius: radius,
            onTap: enabled ? onPressed : null,
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: size == BtnSize.sm ? 12 : 16),
              child: content,
            ),
          ),
        ),
      ),
    );
  }
}

/// The web `Field`: a medium 14px label above its input.
class LabeledField extends StatelessWidget {
  const LabeledField({super.key, required this.label, required this.child});

  final String label;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Text(label, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
      const SizedBox(height: 6),
      child,
    ],
  );
}

/// The web `FormError`: critical text with an alert icon, no box.
class FormError extends StatelessWidget {
  const FormError(this.message, {super.key});

  final String message;

  @override
  Widget build(BuildContext context) => Row(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const Padding(
        padding: EdgeInsets.only(top: 2),
        child: Icon(Icons.error_outline, size: 16, color: Palette.critical),
      ),
      const SizedBox(width: 8),
      Expanded(
        child: Text(message, style: const TextStyle(fontSize: 14, color: Palette.critical)),
      ),
    ],
  );
}

enum Tone { good, warning, critical, muted }

Color toneColor(Tone tone) => switch (tone) {
  Tone.good => Palette.good,
  Tone.warning => Palette.warning,
  Tone.critical => Palette.critical,
  Tone.muted => Palette.mutedForeground,
};

/// A note in an inset box, for context that is not an error.
class Notice extends StatelessWidget {
  const Notice(this.text, {super.key, this.tone = Tone.muted, this.icon, this.action});

  final String text;
  final Tone tone;
  final IconData? icon;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final duration = Motion.of(context, Motion.normal);
    final iconData = icon ?? _defaultIcon;
    return AnimatedContainer(
      duration: duration,
      curve: Motion.curve,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: tone == Tone.muted ? Palette.panelRaised : toneColor(tone).withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(Radii.lg),
        border: Border.all(color: tone == Tone.muted ? Palette.border : toneColor(tone).withValues(alpha: 0.3)),
      ),
      child: AnimatedSize(
        duration: duration,
        curve: Motion.curve,
        alignment: Alignment.topCenter,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Padding(
                  padding: const EdgeInsets.only(top: 1),
                  child: Swap(
                    id: (iconData, tone),
                    child: Icon(iconData, size: 16, color: toneColor(tone)),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(text, style: const TextStyle(fontSize: 13, height: 1.45, color: Palette.foreground)),
                ),
              ],
            ),
            if (action != null) ...[const SizedBox(height: 10), action!],
          ],
        ),
      ),
    );
  }

  IconData get _defaultIcon => switch (tone) {
    Tone.good => Icons.check_circle_outline,
    Tone.warning => Icons.warning_amber_rounded,
    Tone.critical => Icons.error_outline,
    Tone.muted => Icons.info_outline,
  };
}

/// The web HUD `Panel`: a 44px header with a semibold title and mono meta.
class Panel extends StatelessWidget {
  const Panel({super.key, required this.title, this.meta, this.actions, required this.child, this.padded = true});

  final String title;
  final String? meta;
  final Widget? actions;
  final Widget child;
  final bool padded;

  @override
  Widget build(BuildContext context) => Container(
    clipBehavior: Clip.antiAlias,
    decoration: BoxDecoration(color: Palette.panel, borderRadius: BorderRadius.circular(Radii.xl)),
    foregroundDecoration: BoxDecoration(
      borderRadius: BorderRadius.circular(Radii.xl),
      border: Border.all(color: Palette.border),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          height: 44,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Row(
              children: [
                Text(title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                const Spacer(),
                if (meta != null) Text(meta!, style: mono(size: 11, color: Palette.mutedForeground)),
                if (meta != null && actions != null) const SizedBox(width: 12),
                if (actions case final actions?) Swap(child: actions),
              ],
            ),
          ),
        ),
        Padding(padding: padded ? const EdgeInsets.fromLTRB(16, 0, 16, 16) : EdgeInsets.zero, child: child),
      ],
    ),
  );
}

/// The web `SettingRow`: a title, one short line, and the action.
class SettingRow extends StatelessWidget {
  const SettingRow({super.key, required this.title, required this.description, this.trailing});

  final String title;
  final Widget description;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
    child: Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
              const SizedBox(height: 2),
              DefaultTextStyle.merge(
                style: const TextStyle(fontSize: 12, color: Palette.mutedForeground),
                child: description,
              ),
            ],
          ),
        ),
        if (trailing != null) ...[const SizedBox(width: 16), trailing!],
      ],
    ),
  );
}

enum BadgeVariant { neutral, outline, live, warning }

class Tag extends StatelessWidget {
  const Tag(this.label, {super.key, this.variant = BadgeVariant.neutral, this.icon});

  final String label;
  final BadgeVariant variant;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final (Color? fill, Color text, Border? border) = switch (variant) {
      BadgeVariant.neutral => (Palette.muted, Palette.foreground, null),
      BadgeVariant.outline => (null, Palette.mutedForeground, Border.all(color: Palette.border)),
      BadgeVariant.live => (Palette.good.withValues(alpha: 0.12), Palette.good, null),
      BadgeVariant.warning => (Palette.warning.withValues(alpha: 0.12), Palette.warning, null),
    };
    return AnimatedContainer(
      duration: Motion.of(context, Motion.normal),
      curve: Motion.curve,
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(color: fill, border: border, borderRadius: BorderRadius.circular(Radii.md)),
      child: Swap(
        id: (label, variant, icon),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (icon != null) ...[Icon(icon, size: 12, color: text), const SizedBox(width: 6)],
            Text(
              label,
              style: TextStyle(fontSize: 12, fontWeight: FontWeight.w500, color: text),
            ),
          ],
        ),
      ),
    );
  }
}

/// State always ships with an icon and a text label.
class StatusLabel extends StatelessWidget {
  const StatusLabel({super.key, required this.tone, required this.label, required this.icon});

  final Tone tone;
  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) => Swap(
    id: (tone, label, icon),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, size: 14, color: toneColor(tone)),
        const SizedBox(width: 6),
        Text(label, style: const TextStyle(fontSize: 12, color: Palette.foreground)),
      ],
    ),
  );
}

/// Stat cells in a `gap-px rounded-lg border bg-border` grid.
class StatGrid extends StatelessWidget {
  const StatGrid({super.key, required this.cells});

  final List<(String, String)> cells;

  @override
  Widget build(BuildContext context) => Container(
    clipBehavior: Clip.antiAlias,
    decoration: BoxDecoration(color: Palette.border, borderRadius: BorderRadius.circular(Radii.lg)),
    foregroundDecoration: BoxDecoration(
      borderRadius: BorderRadius.circular(Radii.lg),
      border: Border.all(color: Palette.border),
    ),
    child: IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final (i, (label, value)) in cells.indexed) ...[
            if (i > 0) const SizedBox(width: 1),
            Expanded(
              child: Container(
                color: Palette.panel,
                padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(fontSize: 12, color: Palette.mutedForeground),
                    ),
                    const SizedBox(height: 4),
                    FittedBox(
                      fit: BoxFit.scaleDown,
                      alignment: Alignment.centerLeft,
                      child: Text(value, style: mono(size: 15, weight: FontWeight.w500)),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    ),
  );
}

/// The web `AuthForm`: a semibold title, a muted line, then the form.
class AuthForm extends StatelessWidget {
  const AuthForm({super.key, required this.title, required this.description, required this.children, this.footer});

  final String title;
  final String description;
  final List<Widget> children;
  final Widget? footer;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 384),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          title,
          style: const TextStyle(fontSize: 30, fontWeight: FontWeight.w600, letterSpacing: -0.75, height: 1.2),
        ),
        const SizedBox(height: 8),
        Text(description, style: const TextStyle(fontSize: 16, color: Palette.mutedForeground)),
        const SizedBox(height: 32),
        ...children,
        if (footer != null) ...[
          const SizedBox(height: 32),
          DefaultTextStyle.merge(
            style: const TextStyle(fontSize: 14, color: Palette.mutedForeground),
            textAlign: TextAlign.center,
            child: footer!,
          ),
        ],
      ],
    ),
  );
}

/// The signed-out layout: the wordmark in a 64px header, content centered.
class AuthScaffold extends StatelessWidget {
  const AuthScaffold({super.key, required this.child, this.headerAction});

  final Widget child;
  final Widget? headerAction;

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: Column(
        children: [
          SizedBox(
            height: 64,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 24),
              child: Row(children: [const Wordmark(), const Spacer(), ?headerAction]),
            ),
          ),
          Expanded(
            child: Center(
              child: SingleChildScrollView(padding: const EdgeInsets.fromLTRB(24, 16, 24, 48), child: child),
            ),
          ),
        ],
      ),
    ),
  );
}

class Loading extends StatelessWidget {
  const Loading({super.key});

  @override
  Widget build(BuildContext context) =>
      const Center(child: SizedBox.square(dimension: 20, child: CircularProgressIndicator(strokeWidth: 2)));
}

/// The web `SidebarGroupLabel`: a small muted heading over a group.
class SectionLabel extends StatelessWidget {
  const SectionLabel(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(4, 0, 4, 8),
    child: Text(
      text,
      style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w500, color: Palette.mutedForeground),
    ),
  );
}

/// Rows in one bordered panel, split by hairlines.
class RowGroup extends StatelessWidget {
  const RowGroup({super.key, required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Container(
    clipBehavior: Clip.antiAlias,
    decoration: BoxDecoration(color: Palette.panel, borderRadius: BorderRadius.circular(Radii.xl)),
    foregroundDecoration: BoxDecoration(
      borderRadius: BorderRadius.circular(Radii.xl),
      border: Border.all(color: Palette.border),
    ),
    child: RevealColumn(
      children: [
        for (final (i, child) in children.indexed)
          Column(
            key: child.key,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [if (i > 0) const Divider(height: 1), child],
          ),
      ],
    ),
  );
}

/// A tappable row that opens a page.
class NavRow extends StatelessWidget {
  const NavRow({
    super.key,
    required this.icon,
    required this.label,
    this.detail,
    this.selected = false,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final String? detail;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Material(
    color: selected ? Palette.muted : Colors.transparent,
    child: InkWell(
      onTap: onTap,
      child: SizedBox(
        height: 52,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Row(
            children: [
              Icon(icon, size: 18, color: selected ? Palette.hud : Palette.mutedForeground),
              const SizedBox(width: 12),
              Expanded(
                child: Text(label, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w500)),
              ),
              if (detail != null) ...[
                Text(detail!, style: mono(size: 13, color: Palette.mutedForeground)),
                const SizedBox(width: 6),
              ],
              const Icon(Icons.chevron_right, size: 18, color: Palette.subtleForeground),
            ],
          ),
        ),
      ),
    ),
  );
}
