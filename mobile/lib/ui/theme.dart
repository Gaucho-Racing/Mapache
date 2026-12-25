import 'package:material_ui/material_ui.dart';

/// The web app's dark tokens (`web/src/index.css`).
abstract final class Palette {
  static const background = Color(0xFF050506);
  static const panel = Color(0xFF0C0D10);
  static const panelRaised = Color(0xFF14161B);
  static const muted = Color(0xFF181A20);
  static const foreground = Color(0xFFF2F3F5);
  static const mutedForeground = Color(0xFF8D93A0);
  static const subtleForeground = Color(0xFF5B616D);
  static const border = Color(0x12FFFFFF);
  static const borderStrong = Color(0x24FFFFFF);
  static const inputFill = Color(0x0BFFFFFF);
  static const hud = Color(0xFFFF2BB8);
  static const grPurple = Color(0xFF8412FC);
  static const grPink = Color(0xFFE105A3);
  static const good = Color(0xFF0AAC23);
  static const warning = Color(0xFFFBB315);
  static const critical = Color(0xFFDC3C3D);
}

/// Widths in logical pixels that keep pages readable on wide screens, such as
/// an unfolded iPhone Duo or an iPad.
abstract final class Layout {
  static const page = 640.0;
  static const widePage = 1040.0;
  static const columns = 720.0;
  static const tabBar = 440.0;
}

/// The width left for content once the safe area on either side, such as the
/// iPhone Duo's side strip, is taken out.
double contentWidth(BuildContext context) {
  final padding = MediaQuery.viewPaddingOf(context);
  return MediaQuery.sizeOf(context).width - padding.left - padding.right;
}

abstract final class Radii {
  static const md = 8.0;
  static const lg = 10.0;
  static const xl = 14.0;
}

TextStyle mono({double size = 13, FontWeight weight = FontWeight.w400, Color color = Palette.foreground}) => TextStyle(
  fontFamily: 'GeistMono',
  fontSize: size,
  fontWeight: weight,
  color: color,
  fontFeatures: const [FontFeature.tabularFigures()],
);

TextStyle display({double size = 28, Color color = Palette.foreground}) => TextStyle(
  fontFamily: 'ChakraPetch',
  fontSize: size,
  fontWeight: FontWeight.w700,
  height: 1,
  color: color,
  fontFeatures: const [FontFeature.tabularFigures()],
);

ThemeData buildTheme() {
  const scheme = ColorScheme.dark(
    primary: Palette.foreground,
    onPrimary: Palette.background,
    secondary: Palette.panelRaised,
    onSecondary: Palette.foreground,
    surface: Palette.background,
    onSurface: Palette.foreground,
    onSurfaceVariant: Palette.mutedForeground,
    surfaceContainerLowest: Palette.background,
    surfaceContainerLow: Palette.panel,
    surfaceContainer: Palette.panel,
    surfaceContainerHigh: Palette.panelRaised,
    surfaceContainerHighest: Palette.panelRaised,
    outline: Palette.borderStrong,
    outlineVariant: Palette.border,
    error: Palette.critical,
  );
  final base = ThemeData(useMaterial3: true, colorScheme: scheme, fontFamily: 'Inter', brightness: Brightness.dark);
  final inputBorder = OutlineInputBorder(
    borderRadius: BorderRadius.circular(Radii.md),
    borderSide: const BorderSide(color: Palette.borderStrong),
  );
  return base.copyWith(
    scaffoldBackgroundColor: Palette.background,
    splashFactory: NoSplash.splashFactory,
    textTheme: base.textTheme.apply(bodyColor: Palette.foreground, displayColor: Palette.foreground),
    textSelectionTheme: const TextSelectionThemeData(
      cursorColor: Palette.foreground,
      selectionColor: Color(0x66FF2BB8),
      selectionHandleColor: Palette.hud,
    ),
    inputDecorationTheme: InputDecorationTheme(
      isDense: true,
      filled: true,
      fillColor: Palette.inputFill,
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
      hintStyle: const TextStyle(color: Palette.mutedForeground, fontSize: 15),
      border: inputBorder,
      enabledBorder: inputBorder,
      disabledBorder: inputBorder,
      focusedBorder: inputBorder.copyWith(borderSide: const BorderSide(color: Palette.hud, width: 1.5)),
    ),
    dividerTheme: const DividerThemeData(color: Palette.border, space: 1, thickness: 1),
    progressIndicatorTheme: const ProgressIndicatorThemeData(color: Palette.foreground),
    popupMenuTheme: PopupMenuThemeData(
      color: Palette.panelRaised,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(Radii.lg),
        side: const BorderSide(color: Palette.border),
      ),
      textStyle: const TextStyle(fontFamily: 'Inter', fontSize: 14, color: Palette.foreground),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: Palette.panel,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(Radii.xl),
        side: const BorderSide(color: Palette.border),
      ),
      titleTextStyle: const TextStyle(
        fontFamily: 'Inter',
        fontSize: 18,
        fontWeight: FontWeight.w600,
        color: Palette.foreground,
      ),
      contentTextStyle: const TextStyle(
        fontFamily: 'Inter',
        fontSize: 14,
        color: Palette.mutedForeground,
        height: 1.45,
      ),
    ),
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: Palette.panel,
      surfaceTintColor: Colors.transparent,
      showDragHandle: true,
      dragHandleColor: Palette.borderStrong,
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: Palette.panelRaised,
      contentTextStyle: const TextStyle(fontFamily: 'Inter', fontSize: 14, color: Palette.foreground),
      behavior: SnackBarBehavior.floating,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(Radii.lg),
        side: const BorderSide(color: Palette.border),
      ),
    ),
  );
}
