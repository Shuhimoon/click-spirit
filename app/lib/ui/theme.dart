import 'package:flutter/material.dart';

/// Soft mint palette and typography for 點擊精靈.
class ClickSpiritColors {
  const ClickSpiritColors._();

  /// Main mint green: buttons, selection, links.
  static const accent = Color(0xFF4FA382);

  /// Pale mint for chips, badges and tinted fills.
  static const accentSoft = Color(0xFFDDF0E6);

  /// Soft coral for delete and emergency stop.
  static const danger = Color(0xFFE07A6E);

  /// Coral for recording.
  static const record = Color(0xFFE88B7D);

  static const success = Color(0xFF5BB58A);
  static const warning = Color(0xFFE6A35C);

  static const labelLight = Color(0xFF2B463B);
  static const secondaryLabelLight = Color(0xFF7C958A);
  static const tertiaryLabelLight = Color(0x807C958A);
  static const labelDark = Color(0xFFE8F3EE);
  static const secondaryLabelDark = Color(0xFF9DB5AA);
  static const tertiaryLabelDark = Color(0x809DB5AA);

  static const systemGray = Color(0xFF8FA39A);

  /// Card fill on the light background.
  static const cardLight = Color(0xFFFCFEFD);

  /// Card fill on the dark background.
  static const cardDark = Color(0xFF1B2A24);

  /// Field fill on the light background.
  static const fieldLight = Color(0xFFEDF6F1);

  static bool isDark(BuildContext context) => Theme.of(context).brightness == Brightness.dark;

  static Color label(BuildContext context) => isDark(context) ? labelDark : labelLight;

  static Color secondary(BuildContext context) => isDark(context) ? secondaryLabelDark : secondaryLabelLight;

  static Color tertiary(BuildContext context) => isDark(context) ? tertiaryLabelDark : tertiaryLabelLight;

  static Color card(BuildContext context) => isDark(context) ? cardDark : cardLight;
}

/// Corner radii: everything is rounded, nothing sharp.
class ClickSpiritRadius {
  const ClickSpiritRadius._();

  static const double card = 24;
  static const double field = 18;
  static const double dialog = 32;
}

class ClickSpiritTheme {
  const ClickSpiritTheme._();

  static const fontFallback = <String>[
    'SF Pro Text',
    '.AppleSystemUIFont',
    'Inter',
    'Noto Sans CJK TC',
    'PingFang TC',
    'Microsoft JhengHei',
  ];

  static ThemeData light() => _build(Brightness.light);

  static ThemeData dark() => _build(Brightness.dark);

  static InputDecoration fieldDecoration(BuildContext context) {
    final dark = ClickSpiritColors.isDark(context);
    final radius = BorderRadius.circular(ClickSpiritRadius.field);
    final hairline = dark ? Colors.white.withValues(alpha: 0.10) : Colors.black.withValues(alpha: 0.06);
    final fill = dark ? Colors.white.withValues(alpha: 0.07) : ClickSpiritColors.fieldLight;
    OutlineInputBorder edge(Color color, [double width = 1]) {
      return OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: color, width: width),
      );
    }

    return InputDecoration(
      isDense: true,
      filled: true,
      fillColor: fill,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 13),
      border: edge(hairline),
      enabledBorder: edge(hairline),
      disabledBorder: edge(hairline),
      focusedBorder: edge(ClickSpiritColors.accent, 1.5),
      errorBorder: edge(ClickSpiritColors.danger),
      focusedErrorBorder: edge(ClickSpiritColors.danger, 1.5),
    );
  }

  static ThemeData _build(Brightness brightness) {
    final dark = brightness == Brightness.dark;
    final scheme = dark ? _darkScheme : _lightScheme;
    final label = dark ? ClickSpiritColors.labelDark : ClickSpiritColors.labelLight;
    final secondary = dark ? ClickSpiritColors.secondaryLabelDark : ClickSpiritColors.secondaryLabelLight;
    final onGlass = dark ? Colors.white.withValues(alpha: 0.06) : ClickSpiritColors.fieldLight;
    final hairline = dark ? Colors.white.withValues(alpha: 0.10) : Colors.black.withValues(alpha: 0.06);

    return ThemeData(
      useMaterial3: true,
      brightness: brightness,
      colorScheme: scheme,
      fontFamily: fontFallback.first,
      fontFamilyFallback: fontFallback,
      scaffoldBackgroundColor: Colors.transparent,
      canvasColor: dark ? const Color(0xFF0F1A16) : const Color(0xFFF1F8F4),
      splashFactory: InkRipple.splashFactory,
      highlightColor: ClickSpiritColors.accent.withValues(alpha: 0.06),
      splashColor: ClickSpiritColors.accent.withValues(alpha: 0.08),
      applyElevationOverlayColor: false,
      textTheme: _text(label, secondary),
      iconTheme: IconThemeData(color: label, size: 22),
      dividerColor: hairline,
      appBarTheme: AppBarThemeData(
        backgroundColor: Colors.transparent,
        foregroundColor: label,
        elevation: 0,
        scrolledUnderElevation: 0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        centerTitle: false,
        titleSpacing: 24,
        toolbarHeight: 64,
        actionsPadding: const EdgeInsets.only(right: 12),
        iconTheme: IconThemeData(color: ClickSpiritColors.accent, size: 22),
        actionsIconTheme: const IconThemeData(color: ClickSpiritColors.accent, size: 22),
        titleTextStyle: _style(
          size: 26,
          weight: FontWeight.w600,
          letterSpacing: -0.4,
          height: 1.1,
          color: label,
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: Colors.transparent,
        elevation: 0,
        shadowColor: Colors.transparent,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(ClickSpiritRadius.dialog)),
        clipBehavior: Clip.none,
        titleTextStyle: _style(size: 20, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.25, color: label),
        contentTextStyle: _style(size: 14, weight: FontWeight.w400, letterSpacing: -0.1, height: 1.4, color: label),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: ClickSpiritColors.accent,
          textStyle: _style(size: 15, weight: FontWeight.w600, letterSpacing: -0.2, height: 1.2),
          visualDensity: VisualDensity.compact,
        ),
      ),
      iconButtonTheme: IconButtonThemeData(
        style: IconButton.styleFrom(
          foregroundColor: ClickSpiritColors.accent,
          visualDensity: VisualDensity.compact,
        ),
      ),
      segmentedButtonTheme: SegmentedButtonThemeData(
        style: ButtonStyle(
          visualDensity: VisualDensity.compact,
          textStyle: WidgetStatePropertyAll(
            _style(size: 13, weight: FontWeight.w600, letterSpacing: -0.2, height: 1.2),
          ),
          backgroundColor: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.selected)) return ClickSpiritColors.accent;
            return onGlass;
          }),
          foregroundColor: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.selected)) return Colors.white;
            return label;
          }),
          side: WidgetStatePropertyAll(BorderSide(color: hairline)),
          shape: const WidgetStatePropertyAll(
            StadiumBorder(),
          ),
        ),
      ),
      textSelectionTheme: TextSelectionThemeData(
        cursorColor: ClickSpiritColors.accent,
        selectionColor: ClickSpiritColors.accent.withValues(alpha: 0.28),
        selectionHandleColor: ClickSpiritColors.accent,
      ),
      switchTheme: SwitchThemeData(
        thumbColor: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.selected)) return Colors.white;
          return dark ? const Color(0xFFE8F3EE) : Colors.white;
        }),
        trackColor: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.selected)) return ClickSpiritColors.accent;
          return dark ? Colors.white.withValues(alpha: 0.18) : const Color(0xFFD5E2DB);
        }),
        trackOutlineColor: const WidgetStatePropertyAll(Colors.transparent),
      ),
      progressIndicatorTheme: const ProgressIndicatorThemeData(color: ClickSpiritColors.accent),
      tooltipTheme: TooltipThemeData(
        textStyle: _style(size: 12, weight: FontWeight.w500, height: 1.2, color: Colors.white),
        decoration: BoxDecoration(
          color: dark ? const Color(0xF02B463B) : const Color(0xF02B463B),
          borderRadius: BorderRadius.circular(12),
        ),
        waitDuration: const Duration(milliseconds: 400),
      ),
    );
  }

  static const _lightScheme = ColorScheme(
    brightness: Brightness.light,
    primary: ClickSpiritColors.accent,
    onPrimary: Colors.white,
    primaryContainer: ClickSpiritColors.accentSoft,
    onPrimaryContainer: Color(0xFF1E4A3A),
    secondary: ClickSpiritColors.systemGray,
    onSecondary: Colors.white,
    secondaryContainer: Color(0xFFE6EFEA),
    onSecondaryContainer: ClickSpiritColors.labelLight,
    tertiary: ClickSpiritColors.success,
    onTertiary: Colors.white,
    tertiaryContainer: Color(0xFFDDF3E6),
    onTertiaryContainer: Color(0xFF1E4A3A),
    error: ClickSpiritColors.danger,
    onError: Colors.white,
    errorContainer: Color(0xFFFBE4E0),
    onErrorContainer: Color(0xFF5C1F17),
    surface: ClickSpiritColors.cardLight,
    onSurface: ClickSpiritColors.labelLight,
    onSurfaceVariant: ClickSpiritColors.secondaryLabelLight,
    outline: Color(0xFFC9DAD1),
    outlineVariant: Color(0xFFE1ECE6),
    shadow: Color(0xFF1E4A3A),
    scrim: Colors.black,
    inverseSurface: ClickSpiritColors.labelLight,
    onInverseSurface: Colors.white,
    inversePrimary: Color(0xFF8FD3B6),
    surfaceTint: Colors.transparent,
  );

  static const _darkScheme = ColorScheme(
    brightness: Brightness.dark,
    primary: Color(0xFF6CC4A0),
    onPrimary: Color(0xFF0C2A1F),
    primaryContainer: Color(0xFF24493B),
    onPrimaryContainer: ClickSpiritColors.accentSoft,
    secondary: ClickSpiritColors.systemGray,
    onSecondary: Color(0xFF0F1A16),
    secondaryContainer: Color(0xFF26352F),
    onSecondaryContainer: ClickSpiritColors.labelDark,
    tertiary: ClickSpiritColors.success,
    onTertiary: Color(0xFF0C2A1F),
    tertiaryContainer: Color(0xFF24493B),
    onTertiaryContainer: ClickSpiritColors.accentSoft,
    error: ClickSpiritColors.danger,
    onError: Colors.white,
    errorContainer: Color(0xFF5C1F17),
    onErrorContainer: Color(0xFFFBE4E0),
    surface: ClickSpiritColors.cardDark,
    onSurface: ClickSpiritColors.labelDark,
    onSurfaceVariant: ClickSpiritColors.secondaryLabelDark,
    outline: Color(0xFF3E5249),
    outlineVariant: Color(0xFF2E3F38),
    shadow: Colors.black,
    scrim: Colors.black,
    inverseSurface: ClickSpiritColors.labelDark,
    onInverseSurface: Color(0xFF0F1A16),
    inversePrimary: ClickSpiritColors.accent,
    surfaceTint: Colors.transparent,
  );

  static TextTheme _text(Color label, Color secondary) {
    return TextTheme(
      displayLarge: _style(size: 34, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.15, color: label),
      displayMedium: _style(size: 28, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.15, color: label),
      displaySmall: _style(size: 24, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.2, color: label),
      headlineLarge: _style(size: 28, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.2, color: label),
      headlineMedium: _style(size: 22, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.25, color: label),
      headlineSmall: _style(size: 20, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.25, color: label),
      titleLarge: _style(size: 20, weight: FontWeight.w600, letterSpacing: -0.4, height: 1.25, color: label),
      titleMedium: _style(size: 16, weight: FontWeight.w600, letterSpacing: -0.2, height: 1.3, color: label),
      titleSmall: _style(size: 14, weight: FontWeight.w600, letterSpacing: -0.2, height: 1.3, color: label),
      bodyLarge: _style(size: 16, weight: FontWeight.w400, letterSpacing: -0.2, height: 1.45, color: label),
      bodyMedium: _style(size: 14, weight: FontWeight.w400, letterSpacing: -0.1, height: 1.4, color: label),
      bodySmall: _style(size: 12, weight: FontWeight.w400, height: 1.35, color: secondary),
      labelLarge: _style(size: 14, weight: FontWeight.w600, letterSpacing: -0.1, height: 1.2, color: label),
      labelMedium: _style(size: 12, weight: FontWeight.w600, height: 1.2, color: secondary),
      labelSmall: _style(size: 11, weight: FontWeight.w500, height: 1.2, color: secondary),
    );
  }

  static TextStyle _style({
    required double size,
    required FontWeight weight,
    double letterSpacing = 0,
    double height = 1.35,
    Color? color,
  }) {
    return TextStyle(
      fontSize: size,
      fontWeight: weight,
      letterSpacing: letterSpacing,
      height: height,
      color: color,
      fontFamily: fontFallback.first,
      fontFamilyFallback: fontFallback,
    );
  }
}
