import 'package:flutter/material.dart';

abstract final class AppColors {
  static const background = Color(0xFFFFFFFF);
  static const bgTop = Color(0xFFF0F3F0);
  static const bgBottom = background;
  static const accent = Color(0xFF123D2A);
  static const accentBg = Color(0xFFE8F0E9);
  static const secondaryAccent = Color(0xFF527C61);
  static const connected = accent;
  static const inactive = Color(0xFFB34235);
  static const surface = bgTop;
  static const surfaceBorder = Color(0xFFADB9B0);
  static const circleBtn = accentBg;
  static const iconLight = Color(0xFF17231D);
  static const textPrimary = iconLight;
  static const textSecondary = Color(0xFF505C55);
  static const textOnPro = textSecondary;
  static const chevron = textSecondary;
  static const proYellow = accent;
  static const proBg = accentBg;
  static const proBorder = surfaceBorder;
  static const proBtnBg = accentBg;
  static const proBtnBorder = surfaceBorder;
  static const darkGreen = Color(0xFF0B3022);
}

/// Contextual colours keep all screens in step with the selected appearance.
class VetkaPalette {
  VetkaPalette.of(
    BuildContext context, {
    bool legacyLight = false,
    this.readableText = false,
  }) : dark = !legacyLight && Theme.of(context).brightness == Brightness.dark,
       highContrast = !legacyLight && MediaQuery.highContrastOf(context);
  final bool readableText;
  Color get onAccent => dark ? AppColors.darkGreen : Colors.white;
  final bool dark;
  final bool highContrast;
  Color get background => dark ? const Color(0xFF101A15) : AppColors.background;
  Color get bgTop => dark ? const Color(0xFF1B2921) : AppColors.bgTop;
  Color get bgBottom => background;
  Color get accent => dark ? const Color(0xFFA4CCAD) : AppColors.accent;
  Color get accentBg => dark ? const Color(0xFF263D2E) : AppColors.accentBg;
  Color get secondaryAccent =>
      dark ? const Color(0xFF9ABAA2) : AppColors.secondaryAccent;
  Color get connected => accent;
  Color get inactive => dark ? const Color(0xFFFFA397) : AppColors.inactive;
  Color get surface => bgTop;
  Color get surfaceBorder =>
      dark ? const Color(0xFF52665A) : AppColors.surfaceBorder;
  Color get borderStrong =>
      dark ? const Color(0xFF83998B) : const Color(0xFF758279);
  Color get surfaceDisabled =>
      dark ? const Color(0xFF202923) : const Color(0xFFE7EBE8);
  Color get circleBtn => accentBg;
  Color get iconLight => textPrimary;
  Color get textPrimary =>
      dark ? const Color(0xFFF0F5F1) : AppColors.textPrimary;
  Color get textSecondary =>
      dark ? const Color(0xFFA6B5AB) : AppColors.textSecondary;
  Color get textOnPro => textSecondary;
  Color get chevron => textSecondary;
  Color get proYellow => accent;
  Color get proBg => accentBg;
  Color get proBorder => surfaceBorder;
  Color get proBtnBg => accentBg;
  Color get proBtnBorder => surfaceBorder;
}

abstract final class VetkaTokens {
  static const scrim = Color(0x66000000);
  static const modalRadius = BorderRadius.all(Radius.circular(18));
  static const gap = 12.0;
  static const inset = 16.0;
  static const radius = 24.0;
  static const motion = Duration(milliseconds: 180);
  static Duration expansion(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context)
      ? Duration.zero
      : const Duration(milliseconds: 240);
  static Duration duration(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context) ? Duration.zero : motion;
  static ThemeData get theme => appearance(Brightness.light);
  static ThemeData get darkTheme => appearance(Brightness.dark);
  static ThemeData appearance(Brightness brightness) {
    final dark = brightness == Brightness.dark;
    final scheme = dark
        ? const ColorScheme.dark(
            primary: Color(0xFFA4CCAD),
            onPrimary: AppColors.darkGreen,
            secondary: Color(0xFF9ABAA2),
            surface: Color(0xFF101A15),
            onSurface: Color(0xFFF0F5F1),
            error: Color(0xFFFFA397),
          )
        : const ColorScheme.light(
            primary: AppColors.accent,
            onPrimary: Colors.white,
            secondary: AppColors.secondaryAccent,
            surface: Colors.white,
            onSurface: AppColors.textPrimary,
            error: AppColors.inactive,
          );
    final divider = dark ? const Color(0xFF52665A) : AppColors.surfaceBorder;
    final secondary = dark ? const Color(0xFFA6B5AB) : AppColors.textSecondary;
    final card = dark ? const Color(0xFF1B2921) : AppColors.bgTop;
    final modalShape = RoundedRectangleBorder(
      borderRadius: modalRadius,
      side: BorderSide(color: divider),
    );
    return ThemeData(
      dialogTheme: DialogThemeData(
        backgroundColor: card,
        shape: modalShape,
        barrierColor: scrim,
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: card,
        shape: modalShape,
        modalBarrierColor: scrim,
      ),
      disabledColor: secondary,
      focusColor: scheme.primary.withValues(alpha: .14),
      highlightColor: scheme.primary.withValues(alpha: .10),
      useMaterial3: true,
      brightness: brightness,
      colorScheme: scheme,
      scaffoldBackgroundColor: scheme.surface,
      fontFamily: '.SF Pro Text',
      textTheme: TextTheme(
        headlineMedium: TextStyle(
          fontSize: 30,
          fontWeight: FontWeight.w600,
          letterSpacing: -.8,
          color: scheme.onSurface,
        ),
        titleLarge: TextStyle(
          fontSize: 24,
          fontWeight: FontWeight.w600,
          color: scheme.onSurface,
        ),
        titleMedium: TextStyle(
          fontSize: 17,
          fontWeight: FontWeight.w600,
          color: scheme.onSurface,
        ),
        bodyLarge: TextStyle(
          fontSize: 16,
          height: 1.4,
          color: scheme.onSurface,
        ),
        bodyMedium: TextStyle(fontSize: 14, height: 1.4, color: secondary),
        labelLarge: TextStyle(
          fontSize: 14,
          fontWeight: FontWeight.w600,
          color: scheme.primary,
        ),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: scheme.surface,
        foregroundColor: scheme.onSurface,
        elevation: 0,
        scrolledUnderElevation: 0,
        centerTitle: false,
      ),
      dividerColor: divider,
      dividerTheme: DividerThemeData(color: divider, thickness: .5),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: dark ? const Color(0xFF1B2921) : AppColors.bgTop,
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 16,
          vertical: 14,
        ),
        labelStyle: TextStyle(color: secondary),
        hintStyle: TextStyle(color: secondary),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(16),
          borderSide: BorderSide(
            color: dark ? const Color(0xFF83998B) : const Color(0xFF758279),
          ),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(16),
          borderSide: BorderSide(
            color: dark ? const Color(0xFF83998B) : const Color(0xFF758279),
          ),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(16),
          borderSide: BorderSide(color: scheme.primary),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: scheme.primary,
          minimumSize: const Size(44, 44),
        ),
      ),
      snackBarTheme: SnackBarThemeData(
        // Navigation lives inside the shared page surface. Keep messages above
        // its bottom controls so import feedback never swallows a navigation tap.
        behavior: SnackBarBehavior.floating,
        insetPadding: const EdgeInsets.fromLTRB(16, 0, 16, 76),
        backgroundColor: dark ? const Color(0xFF263D2E) : AppColors.accent,
        contentTextStyle: const TextStyle(color: Colors.white),
      ),
    );
  }
}
