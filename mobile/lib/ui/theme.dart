import 'dart:io';

import 'package:material_ui/material_ui.dart';

abstract final class Palette {
  static const background = Color(0xFF050506);
  static const panel = Color(0xFF0C0D10);
  static const panelRaised = Color(0xFF14161B);
  static const foreground = Color(0xFFF2F3F5);
  static const muted = Color(0xFF8D93A0);
  static const border = Color(0x12FFFFFF);
  static const hud = Color(0xFFFF2BB8);
  static const good = Color(0xFF0AAC23);
  static const warning = Color(0xFFFBB315);
  static const critical = Color(0xFFDC3C3D);
}

TextStyle mono({double size = 14, FontWeight weight = FontWeight.w500, Color color = Palette.foreground}) => TextStyle(
  fontFamily: Platform.isIOS ? 'Menlo' : 'monospace',
  fontSize: size,
  fontWeight: weight,
  color: color,
  fontFeatures: const [FontFeature.tabularFigures()],
);

ThemeData buildTheme() {
  const scheme = ColorScheme.dark(
    primary: Palette.hud,
    onPrimary: Colors.white,
    secondary: Palette.hud,
    surface: Palette.background,
    onSurface: Palette.foreground,
    surfaceContainerLow: Palette.panel,
    surfaceContainer: Palette.panel,
    surfaceContainerHigh: Palette.panelRaised,
    outline: Palette.border,
    outlineVariant: Palette.border,
    error: Palette.critical,
  );
  final shape = RoundedRectangleBorder(borderRadius: BorderRadius.circular(10));
  return ThemeData(
    useMaterial3: true,
    colorScheme: scheme,
    scaffoldBackgroundColor: Palette.background,
    appBarTheme: const AppBarTheme(backgroundColor: Palette.background, surfaceTintColor: Colors.transparent),
    cardTheme: CardThemeData(
      color: Palette.panel,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: const BorderSide(color: Palette.border),
      ),
    ),
    dividerTheme: const DividerThemeData(color: Palette.border, space: 1),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Palette.panelRaised,
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(10), borderSide: BorderSide.none),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Palette.hud),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(shape: shape, minimumSize: const Size(0, 48)),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        shape: shape,
        minimumSize: const Size(0, 44),
        foregroundColor: Palette.foreground,
        side: const BorderSide(color: Palette.border),
      ),
    ),
    navigationBarTheme: const NavigationBarThemeData(backgroundColor: Palette.panel, indicatorColor: Color(0x33FF2BB8)),
  );
}
