import 'package:flutter/material.dart';

const display = 'SchibstedGrotesk';
const body = 'IBMPlexSans';
const mono = 'IBMPlexMono';
const tnum = [FontFeature.tabularFigures()];

/// Type scale (DESIGN_SYSTEM 3).
class T {
  static const amountXL = TextStyle(fontFamily: display, fontSize: 44, fontWeight: FontWeight.w800, height: 1.1);
  static const amountL = TextStyle(fontFamily: display, fontSize: 32, fontWeight: FontWeight.w800, height: 1.1);
  static const title = TextStyle(fontFamily: display, fontSize: 22, fontWeight: FontWeight.w700);
  static const heading = TextStyle(fontFamily: display, fontSize: 17, fontWeight: FontWeight.w700);
  static const body = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 15, height: 1.4);
  static const strong = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 15, fontWeight: FontWeight.w600);
  static const caption = TextStyle(fontFamily: 'IBMPlexSans', fontSize: 13, fontWeight: FontWeight.w500);
  static const label = TextStyle(
    fontFamily: 'IBMPlexSans',
    fontSize: 12,
    fontWeight: FontWeight.w600,
    letterSpacing: .72,
  );
  static const receipt = TextStyle(fontFamily: mono, fontSize: 13);
}

/// Each device keeps its own palette. Existing accent preferences remain valid.
enum Palette implements ThemeExtension<Palette> {
  navy(
    'Navy & Coral',
    Color(0xFFF1F5FA),
    Color(0xFF152840),
    Color(0xFF536479),
    Color(0xFFDFE6EF),
    Color(0xFF132942),
    Color(0xFF245284),
    Color(0xFFF05A20),
    Color(0xFFC34414),
    Color(0xFFFFE9DF),
  ),
  sage(
    'Sage & Pine',
    Color(0xFFEAF2EE),
    Color(0xFF152F2C),
    Color(0xFF506660),
    Color(0xFFD9E6DE),
    Color(0xFF103932),
    Color(0xFF246557),
    Color(0xFF087965),
    Color(0xFF086252),
    Color(0xFFD2EDE4),
  ),
  midnight(
    'Midnight',
    Color(0xFF101824),
    Color(0xFFF4F8FF),
    Color(0xFFB3C3D6),
    Color(0xFF2D3C50),
    Color(0xFF283E6A),
    Color(0xFF455A96),
    Color(0xFFE4541E),
    Color(0xFFFFA77D),
    Color(0xFF48332F),
  ),
  orange(
    'Jingga',
    Color(0xFFFAF8F5),
    Color(0xFF17181C),
    Color(0xFF57534E),
    Color(0xFFE7E2DC),
    Color(0xFF8F3206),
    Color(0xFFC2410C),
    Color(0xFFFF6100),
    Color(0xFFC2410C),
    Color(0xFFFFF1E8),
  ),
  ocean(
    'Biru laut',
    Color(0xFFEEF5FC),
    Color(0xFF142946),
    Color(0xFF47607D),
    Color(0xFFD5E4F5),
    Color(0xFF103769),
    Color(0xFF1861B6),
    Color(0xFF1861B6),
    Color(0xFF134684),
    Color(0xFFE5F1FF),
  ),
  iris(
    'Ungu',
    Color(0xFFF5F2FC),
    Color(0xFF271F3F),
    Color(0xFF615374),
    Color(0xFFE4DCF0),
    Color(0xFF39226A),
    Color(0xFF7043BB),
    Color(0xFF7043BB),
    Color(0xFF563394),
    Color(0xFFF0E9FF),
  );

  const Palette(
    this.label,
    this.paper,
    this.ink,
    this.muted,
    this.line,
    this.hero,
    this.heroEnd,
    this.main,
    this.deep,
    this.soft,
  );

  final String label;
  final Color paper, ink, muted, line, hero, heroEnd, main, deep, soft;
  bool get dark => this == midnight;
  Color get surface => dark ? const Color(0xFF1B2737) : Colors.white;
  Color get field => Color.lerp(surface, line, .55)!;
  Color get faint => Color.lerp(muted, surface, .25)!;
  Color get navyInk => dark ? const Color(0xFF0B1220) : ink;
  Color get paid => dark ? const Color(0xFF80E6B4) : const Color(0xFF137243);
  Color get paidSoft => dark ? const Color(0xFF153E34) : const Color(0xFFE1F7EA);
  Color get wait => dark ? const Color(0xFFFFD38C) : const Color(0xFF985009);
  Color get waitSoft => dark ? const Color(0xFF49371F) : const Color(0xFFFFF7E6);
  Color get warnLine => dark ? const Color(0xFF73542C) : const Color(0xFFF5D9A8);
  Color get problem => dark ? const Color(0xFFFFA49B) : const Color(0xFFB42318);
  Color get problemSoft => dark ? const Color(0xFF49272B) : const Color(0xFFFDECEA);
  LinearGradient get gradient =>
      LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [hero, heroEnd]);

  @override
  Type get type => Palette;
  @override
  Palette copyWith() => this;
  @override
  Palette lerp(ThemeExtension<Palette>? other, double t) => other is Palette && t >= .5 ? other : this;
}

extension AppColors on BuildContext {
  Palette get palette => Theme.of(this).extension<Palette>() ?? Palette.navy;
  TextStyle get caption => T.caption.copyWith(color: palette.muted);
  TextStyle get sectionLabel => T.label.copyWith(color: palette.muted);
  Color get accent => palette.main;
  Color get accentDeep => palette.deep;
  Color get accentSoft => palette.soft;
}

ThemeData appTheme([String id = 'navy']) {
  final palette = Palette.values.asNameMap()[id] ?? Palette.navy;

  final base = ThemeData(
    useMaterial3: true,
    extensions: [palette],
    colorScheme: ColorScheme.fromSeed(
      brightness: palette.dark ? Brightness.dark : Brightness.light,
      seedColor: palette.main,
      outlineVariant: palette.line,
      onSurfaceVariant: palette.muted,
      primary: palette.main,
      primaryContainer: palette.soft,
      onPrimaryContainer: palette.deep,
      onPrimary: Colors.white,
      surface: palette.surface,
      onSurface: palette.ink,
      error: palette.problem,
    ),
    scaffoldBackgroundColor: palette.paper,
    fontFamily: body,
    splashFactory: InkSparkle.splashFactory,
  );
  OutlineInputBorder border(Color c, [double w = 1]) => OutlineInputBorder(
    borderRadius: BorderRadius.circular(12),
    borderSide: BorderSide(color: c, width: w),
  );
  return base.copyWith(
    appBarTheme: AppBarTheme(
      backgroundColor: palette.paper,
      foregroundColor: palette.ink,
      elevation: 0,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: T.title.copyWith(color: palette.ink),
    ),
    textTheme: base.textTheme.apply(bodyColor: palette.ink, displayColor: palette.ink, fontFamily: body),
    dividerTheme: DividerThemeData(color: palette.line, thickness: 1, space: 1),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: palette.surface,
      indicatorColor: palette.soft,
      height: 68,
      labelTextStyle: WidgetStateProperty.resolveWith(
        (s) => TextStyle(
          fontFamily: body,
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: s.contains(WidgetState.selected) ? palette.deep : palette.muted,
        ),
      ),
      iconTheme: WidgetStateProperty.resolveWith(
        (s) => IconThemeData(color: s.contains(WidgetState.selected) ? palette.deep : palette.muted),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: palette.main,
        foregroundColor: Colors.white,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: const TextStyle(fontFamily: body, fontSize: 15, fontWeight: FontWeight.w700),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: palette.deep,
        textStyle: const TextStyle(fontFamily: body, fontSize: 15, fontWeight: FontWeight.w600),
      ),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: palette.surface,
      showDragHandle: true,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(14))),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: palette.surface,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      titleTextStyle: T.heading.copyWith(color: palette.ink),
    ),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: palette.navyInk,
      contentTextStyle: const TextStyle(fontFamily: body, color: Colors.white, fontSize: 15),
      behavior: SnackBarBehavior.floating,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
    ),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStateProperty.resolveWith(
        (s) => s.contains(WidgetState.selected) ? Colors.white : palette.faint,
      ),
      trackColor: WidgetStateProperty.resolveWith(
        (s) => s.contains(WidgetState.selected) ? palette.main : palette.field,
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: palette.field,
      hintStyle: TextStyle(color: palette.muted),
      border: border(Colors.transparent),
      enabledBorder: border(Colors.transparent),
      focusedBorder: border(palette.main, 2),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
    ),
  );
}
