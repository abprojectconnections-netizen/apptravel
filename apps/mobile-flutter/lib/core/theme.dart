import 'package:flutter/material.dart';

/// TEP brand tokens — "Sunset Journey".
/// Brand board: warm, friendly, playful, and WCAG-conscious.
class TepColors {
  static const primary = Color(0xFFC2410C);
  static const primaryDeep = Color(0xFF9A3412);
  static const primaryLight = Color(0xFFFFF0E8);
  static const secondary = Color(0xFFFB923C);
  static const coral = Color(0xFFE85D75);
  static const highlight = Color(0xFFEAB308);
  static const ink = Color(0xFF18392B);
  static const muted = Color(0xFF647067);
  static const background = Color(0xFFF3FBF5);
  static const card = Colors.white;
  static const line = Color(0xFFE2E8E3);
  static const success = Color(0xFF15803D);
  static const warning = Color(0xFFB45309);
  static const danger = Color(0xFFB91C1C);
  static const info = Color(0xFF1D4ED8);

  // Compatibility token aliases.
  static const accent = highlight;
  static const partner = Color(0xFF3988A2);
  static const admin = Color(0xFF7C7FC9);
  static const staff = Color(0xFFF59E0B);

  /// Warm "Sunset Journey" gradients for image placeholders and destination cards (pairs: start, end).
  /// Picked by id/index so every card stays on-brand instead of using per-record blue/green colours.
  static const sunsetGradients = <List<Color>>[
    [Color(0xFFC2410C), Color(0xFFFB923C)],
    [Color(0xFF9A3412), Color(0xFFF97316)],
    [Color(0xFFE85D75), Color(0xFFFB923C)],
    [Color(0xFFB45309), Color(0xFFEAB308)],
    [Color(0xFF9A3412), Color(0xFFE85D75)],
    [Color(0xFFEA580C), Color(0xFFFDBA74)],
  ];

  static LinearGradient sunset(int seed) {
    final g = sunsetGradients[seed.abs() % sunsetGradients.length];
    return LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: g);
  }

  /// Status tone shared by every badge (traveler bookings and portal lists alike).
  /// Pending-type states use [warning] (AA contrast on its tint), not the yellow [highlight].
  static Color tone(String state) => switch (state) {
        'approved' || 'published' || 'verified' || 'answered' || 'active' || 'completed' || 'confirmed' || 'paid' || 'succeeded' => success,
        'rejected' || 'suspended' || 'flagged' || 'cancelled' || 'archived' || 'deleted' || 'failed' || 'refunded' => danger,
        'draft' || 'none' => muted,
        _ => warning,
      };
}

/// Corner radii: one scale for the whole app.
class TepRadius {
  static const sm = 10.0; // thumbnails inside rows
  static const md = 14.0; // buttons, inputs, tiles
  static const lg = 16.0; // cards
  static const xl = 20.0; // dialogs, sheets, pills
}

/// Button variants on top of the theme. Use these instead of ad-hoc `styleFrom` calls:
///   FilledButton(...)                                   primary action, full width (52 px)
///   OutlinedButton(...)                                 secondary action, full width (52 px)
///   FilledButton(style: TepButtons.danger, ...)         destructive primary action
///   OutlinedButton(style: TepButtons.dangerOutlined)    destructive secondary action
///   FilledButton(style: TepButtons.onBrand, ...)        white button on an orange/gradient surface
///   + TepButtons.compact(...) for buttons inside list tiles and cards (40 px, content width)
class TepButtons {
  static final danger = FilledButton.styleFrom(backgroundColor: TepColors.danger, foregroundColor: Colors.white);
  static final dangerOutlined = OutlinedButton.styleFrom(
      foregroundColor: TepColors.danger, side: const BorderSide(color: TepColors.danger));
  static final onBrand = FilledButton.styleFrom(backgroundColor: Colors.white, foregroundColor: TepColors.primary);

  static const _compactSize = Size(0, 40);
  static const _compactPadding = EdgeInsets.symmetric(horizontal: 16);
  static const _compactText = TextStyle(fontSize: 14, fontWeight: FontWeight.w600);

  /// Smaller, content-width version of any variant above (or of the theme default when [base] is null).
  static ButtonStyle compact([ButtonStyle? base]) => (base ?? const ButtonStyle()).merge(const ButtonStyle(
        minimumSize: WidgetStatePropertyAll(_compactSize),
        padding: WidgetStatePropertyAll(_compactPadding),
        textStyle: WidgetStatePropertyAll(_compactText),
      ));
}

class TepTheme {
  static const _fallback = ['Noto Sans Thai', 'Sarabun', 'Roboto'];

  static ThemeData light() {
    final scheme = ColorScheme.fromSeed(
      seedColor: TepColors.primary,
      brightness: Brightness.light,
    ).copyWith(
      primary: TepColors.primary,
      onPrimary: Colors.white,
      secondary: TepColors.secondary,
      onSecondary: TepColors.ink,
      surface: TepColors.card,
      onSurface: TepColors.ink,
      error: TepColors.danger,
    );
    const buttonShape = RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(TepRadius.md)));
    const buttonText = TextStyle(fontSize: 16, fontWeight: FontWeight.w600);
    final navLabel = WidgetStateProperty.resolveWith<TextStyle>((states) => TextStyle(
          fontSize: 12,
          fontWeight: states.contains(WidgetState.selected) ? FontWeight.w800 : FontWeight.w600,
          color: states.contains(WidgetState.selected) ? TepColors.primary : TepColors.muted,
        ));
    final navIcon = WidgetStateProperty.resolveWith<IconThemeData>(
        (states) => IconThemeData(color: states.contains(WidgetState.selected) ? TepColors.primary : TepColors.muted));
    final navIndicator = TepColors.secondary.withValues(alpha: 0.30);
    final inputBorder = OutlineInputBorder(
      borderRadius: BorderRadius.circular(TepRadius.md),
      borderSide: const BorderSide(color: TepColors.line),
    );
    return ThemeData(
      useMaterial3: true,
      colorScheme: scheme,
      scaffoldBackgroundColor: TepColors.background,
      fontFamilyFallback: _fallback,
      textTheme: ThemeData.light()
          .textTheme
          .apply(bodyColor: TepColors.ink, displayColor: TepColors.ink),
      appBarTheme: const AppBarTheme(
        backgroundColor: TepColors.primary,
        foregroundColor: Colors.white,
        elevation: 0,
        centerTitle: true,
        titleTextStyle: TextStyle(fontSize: 18, fontWeight: FontWeight.w700, color: Colors.white),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: TepColors.primary,
          foregroundColor: Colors.white,
          minimumSize: const Size.fromHeight(52),
          shape: buttonShape,
          textStyle: buttonText,
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: TepColors.primary,
          side: const BorderSide(color: TepColors.primary),
          minimumSize: const Size.fromHeight(52),
          shape: buttonShape,
          textStyle: buttonText,
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: TepColors.primary,
          shape: buttonShape,
          textStyle: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
        ),
      ),
      floatingActionButtonTheme: const FloatingActionButtonThemeData(
        backgroundColor: TepColors.primary,
        foregroundColor: Colors.white,
        shape: buttonShape,
      ),
      cardTheme: const CardThemeData(
        color: TepColors.card,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.all(Radius.circular(TepRadius.lg)), side: BorderSide(color: TepColors.line)),
      ),
      dialogTheme: const DialogThemeData(
        backgroundColor: Colors.white,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(TepRadius.xl))),
        titleTextStyle: TextStyle(fontSize: 18, fontWeight: FontWeight.w800, color: TepColors.ink),
      ),
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: Colors.white,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(TepRadius.xl))),
      ),
      snackBarTheme: const SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor: TepColors.ink,
        contentTextStyle: TextStyle(color: Colors.white, fontSize: 14),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(TepRadius.md))),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: Colors.white,
        border: inputBorder,
        enabledBorder: inputBorder,
        focusedBorder: inputBorder.copyWith(borderSide: const BorderSide(color: TepColors.primary, width: 1.5)),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: Colors.white,
        surfaceTintColor: Colors.transparent,
        indicatorColor: navIndicator,
        labelTextStyle: navLabel,
        iconTheme: navIcon,
      ),
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: Colors.white,
        indicatorColor: navIndicator,
        selectedIconTheme: const IconThemeData(color: TepColors.primary),
        unselectedIconTheme: const IconThemeData(color: TepColors.muted),
        selectedLabelTextStyle: const TextStyle(color: TepColors.primary, fontWeight: FontWeight.w800),
        unselectedLabelTextStyle: const TextStyle(color: TepColors.muted, fontWeight: FontWeight.w600),
      ),
      tabBarTheme: const TabBarThemeData(
        labelColor: TepColors.primary,
        unselectedLabelColor: TepColors.muted,
        indicatorColor: TepColors.primary,
        labelStyle: TextStyle(fontWeight: FontWeight.w700),
      ),
      chipTheme: ChipThemeData(
        selectedColor: TepColors.secondary.withValues(alpha: 0.35),
        checkmarkColor: TepColors.primaryDeep,
        side: const BorderSide(color: TepColors.line),
        shape: const StadiumBorder(),
        labelStyle: const TextStyle(fontWeight: FontWeight.w600),
      ),
      listTileTheme: const ListTileThemeData(iconColor: TepColors.primary),
      progressIndicatorTheme: const ProgressIndicatorThemeData(color: TepColors.primary),
    );
  }
}
