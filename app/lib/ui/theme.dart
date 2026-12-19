import 'package:flutter/material.dart';

/// Design system v2 tokens (docs/DESIGN_SYSTEM.md): warm paper, ink and
/// one orange accent. Colour is for money states only.
class C {
  static const paper = Color(0xFFFAF8F5);
  static const surface = Colors.white;
  static const surface2 = Color(0xFFF3EFEA);
  static const ink = Color(0xFF17181C);
  static const ink2 = Color(0xFF57534E);
  static const ink3 = Color(0xFFA8A29E);
  static const line = Color(0xFFE7E2DC);
  static const accent = Color(0xFFFF6100);
  static const accentDeep = Color(0xFFC2410C);
  static const accentSoft = Color(0xFFFFF1E8);
  static const paid = Color(0xFF15803D);
  static const paidSoft = Color(0xFFEAF6EE);
  static const wait = Color(0xFFB45309);
  static const waitSoft = Color(0xFFFFF7E6);
  static const problem = Color(0xFFB42318);
  static const problemSoft = Color(0xFFFDECEA);

  // Logo colours (wordmark), for the logo only.
  static const brandNavy = Color(0xFF142946);
  static const brandCyan = Color(0xFF05B3D8);

  // v1 names, kept while screens move to the v2 names.
  static const blue = accent;
  static const blueSoft = accentSoft;
  static const muted = ink2;
  static const faint = ink3;
  static const bg = paper;
  static const field = surface2;
  static const green = paid;
  static const greenSoft = paidSoft;
  static const red = problem;
  static const redSoft = problemSoft;
  static const warn = wait;
  static const warnSoft = waitSoft;
  static const warnLine = Color(0xFFF5D9A8);
}

const display = 'SchibstedGrotesk';
const body = 'IBMPlexSans';
const mono = 'IBMPlexMono';
const tnum = [FontFeature.tabularFigures()];

/// Type scale (DESIGN_SYSTEM 3).
class T {
  static const amountXL = TextStyle(fontFamily: display, fontSize: 44, fontWeight: FontWeight.w800, color: C.ink, height: 1.1);
  static const amountL = TextStyle(fontFamily: display, fontSize: 32, fontWeight: FontWeight.w800, color: C.ink, height: 1.1);
  static const title = TextStyle(fontFamily: display, fontSize: 22, fontWeight: FontWeight.w700, color: C.ink);
  static const heading = TextStyle(fontFamily: display, fontSize: 17, fontWeight: FontWeight.w700, color: C.ink);
  static const body = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 15, color: C.ink, height: 1.4);
  static const strong = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 15, fontWeight: FontWeight.w600, color: C.ink);
  static const caption = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 13, fontWeight: FontWeight.w500, color: C.ink2);
  static const label = TextStyle(
    fontFamily: 'IBMPlexSans',
    fontSize: 12,
    fontWeight: FontWeight.w600,
    letterSpacing: .72,
    color: C.ink2,
  );
  static const receipt = TextStyle(fontFamily: mono, fontSize: 13, color: C.ink);
}

ThemeData appTheme() {
  final base = ThemeData(
    useMaterial3: true,
    colorScheme: ColorScheme.fromSeed(
      seedColor: C.accent,
      primary: C.accent,
      onPrimary: Colors.white,
      surface: C.surface,
      onSurface: C.ink,
      error: C.problem,
    ),
    scaffoldBackgroundColor: C.paper,
    fontFamily: body,
    splashFactory: InkSparkle.splashFactory,
  );
  OutlineInputBorder border(Color c, [double w = 1]) =>
      OutlineInputBorder(borderRadius: BorderRadius.circular(12), borderSide: BorderSide(color: c, width: w));
  return base.copyWith(
    appBarTheme: const AppBarTheme(
      backgroundColor: C.paper,
      foregroundColor: C.ink,
      elevation: 0,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: T.title,
    ),
    textTheme: base.textTheme.apply(bodyColor: C.ink, displayColor: C.ink, fontFamily: body),
    dividerTheme: const DividerThemeData(color: C.line, thickness: 1, space: 1),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: C.surface,
      indicatorColor: C.accentSoft,
      height: 68,
      labelTextStyle: WidgetStateProperty.resolveWith(
        (s) => TextStyle(
          fontFamily: body,
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: s.contains(WidgetState.selected) ? C.accentDeep : C.ink2,
        ),
      ),
      iconTheme: WidgetStateProperty.resolveWith(
        (s) => IconThemeData(color: s.contains(WidgetState.selected) ? C.accentDeep : C.ink2),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: C.accent,
        foregroundColor: Colors.white,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontFamily: body, fontSize: 15, fontWeight: FontWeight.w700),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: C.accentDeep,
        textStyle: const TextStyle(fontFamily: body, fontSize: 15, fontWeight: FontWeight.w600),
      ),
    ),
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: C.surface,
      showDragHandle: true,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(14))),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: C.surface,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      titleTextStyle: T.heading,
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: C.ink,
      contentTextStyle: const TextStyle(fontFamily: body, color: Colors.white, fontSize: 15),
      behavior: SnackBarBehavior.floating,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
    ),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? Colors.white : C.ink3),
      trackColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? C.accent : C.surface2),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: C.surface2,
      hintStyle: const TextStyle(color: C.ink3),
      border: border(Colors.transparent),
      enabledBorder: border(Colors.transparent),
      focusedBorder: border(C.accent, 2),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
    ),
  );
}
