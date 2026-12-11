import 'dart:ui';

import 'package:flutter/material.dart';

import 'theme.dart';

/// Soft mint gradient with two faint color pools. No blur filters, so it is
/// cheap to draw on phones.
class GlassBackground extends StatelessWidget {
  const GlassBackground({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final dark = ClickSpiritColors.isDark(context);
    return Stack(
      fit: StackFit.expand,
      children: [
        RepaintBoundary(child: _Wash(dark: dark)),
        child,
      ],
    );
  }
}

class _Wash extends StatelessWidget {
  const _Wash({required this.dark});

  final bool dark;

  @override
  Widget build(BuildContext context) {
    return Stack(
      fit: StackFit.expand,
      children: [
        DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors:
                  dark ? const [Color(0xFF0F1A16), Color(0xFF142520)] : const [Color(0xFFF1F8F4), Color(0xFFE2F1E9)],
            ),
          ),
        ),
        _pool(dark ? const Color(0xFF2E6B54) : const Color(0xFFCDEBDC), const Alignment(-1.0, -0.9), dark ? 0.35 : 0.8),
        _pool(dark ? const Color(0xFF3C5F52) : const Color(0xFFFBE9DF), const Alignment(1.0, 0.9), dark ? 0.25 : 0.7),
      ],
    );
  }

  Widget _pool(Color color, Alignment center, double alpha) {
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: RadialGradient(
          center: center,
          radius: 0.9,
          colors: [color.withValues(alpha: alpha), color.withValues(alpha: 0)],
        ),
      ),
    );
  }
}

/// Rounded card: soft fill, faint border and a gentle mint-tinted shadow.
/// [sigma] adds a backdrop blur; it is off by default because blur is costly on
/// phones.
class GlassPanel extends StatelessWidget {
  const GlassPanel({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(16),
    this.radius = ClickSpiritRadius.card,
    this.sigma = 0,
    this.tint,
    this.shadow = true,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final double radius;
  final double sigma;
  final Color? tint;
  final bool shadow;

  @override
  Widget build(BuildContext context) {
    final dark = ClickSpiritColors.isDark(context);
    final r = BorderRadius.circular(radius);
    final border = dark ? Colors.white.withValues(alpha: 0.08) : Colors.white.withValues(alpha: 0.9);
    var fill =
        dark ? ClickSpiritColors.cardDark.withValues(alpha: 0.92) : ClickSpiritColors.cardLight.withValues(alpha: 0.94);
    final overlay = tint;
    if (overlay != null) fill = Color.alphaBlend(overlay, fill);

    // Transparent Material keeps InkWell working when a row is lifted into the
    // reorder overlay, which sits outside the scaffold Material.
    Widget body = ColoredBox(
      color: fill,
      child: Material(
        type: MaterialType.transparency,
        child: Padding(padding: padding, child: child),
      ),
    );
    if (sigma > 0) {
      body = BackdropFilter(
        filter: ImageFilter.blur(sigmaX: sigma, sigmaY: sigma),
        child: body,
      );
    }

    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: r,
        boxShadow: shadow
            ? [
                BoxShadow(
                  color: dark ? Colors.black.withValues(alpha: 0.30) : const Color(0xFF4FA382).withValues(alpha: 0.10),
                  blurRadius: 22,
                  offset: const Offset(0, 8),
                ),
              ]
            : const [],
      ),
      child: Container(
        foregroundDecoration: BoxDecoration(
          borderRadius: r,
          border: Border.all(color: border),
        ),
        child: ClipRRect(borderRadius: r, child: body),
      ),
    );
  }
}

enum GlassButtonVariant { primary, filled, destructive, tinted }

/// Pill button, about 40px tall, without a heavy drop shadow.
class GlassButton extends StatelessWidget {
  const GlassButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.icon,
    this.variant = GlassButtonVariant.tinted,
    this.color,
  });

  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final GlassButtonVariant variant;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    final accent = color ?? _defaultColor(variant);
    final dark = ClickSpiritColors.isDark(context);
    final Color background;
    final Color foreground;
    switch (variant) {
      case GlassButtonVariant.primary:
      case GlassButtonVariant.destructive:
        background = accent;
        foreground = Colors.white;
      case GlassButtonVariant.filled:
        background = accent;
        foreground = Colors.white;
      case GlassButtonVariant.tinted:
        background = accent.withValues(alpha: dark ? 0.22 : 0.12);
        foreground = accent;
    }
    final faded = enabled ? 1.0 : 0.38;

    return Opacity(
      opacity: faded,
      child: Material(
        color: background,
        shape: const StadiumBorder(),
        clipBehavior: Clip.antiAlias,
        elevation: 0,
        child: InkWell(
          onTap: onPressed,
          customBorder: const StadiumBorder(),
          child: DecoratedBox(
            decoration: ShapeDecoration(
              shape: StadiumBorder(
                side: BorderSide(
                  color: variant == GlassButtonVariant.tinted
                      ? accent.withValues(alpha: 0.16)
                      : Colors.white.withValues(alpha: 0.28),
                ),
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: SizedBox(
                height: 40,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (icon != null) ...[
                      Icon(icon, size: 18, color: foreground),
                      const SizedBox(width: 6),
                    ],
                    Text(
                      label,
                      style: TextStyle(
                        color: foreground,
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                        letterSpacing: -0.2,
                        height: 1.1,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  static Color _defaultColor(GlassButtonVariant variant) {
    switch (variant) {
      case GlassButtonVariant.primary:
        return ClickSpiritColors.accent;
      case GlassButtonVariant.filled:
        return ClickSpiritColors.accent;
      case GlassButtonVariant.destructive:
        return ClickSpiritColors.danger;
      case GlassButtonVariant.tinted:
        return ClickSpiritColors.accent;
    }
  }
}

class GlassFieldLabel extends StatelessWidget {
  const GlassFieldLabel(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 12,
          height: 1.2,
          fontWeight: FontWeight.w500,
          color: ClickSpiritColors.secondary(context),
        ),
      ),
    );
  }
}

class GlassTextField extends StatelessWidget {
  const GlassTextField({
    super.key,
    this.fieldKey,
    required this.controller,
    required this.label,
    this.keyboardType,
    this.onChanged,
  });

  final Key? fieldKey;
  final TextEditingController controller;
  final String label;
  final TextInputType? keyboardType;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        GlassFieldLabel(label),
        TextField(
          key: fieldKey,
          controller: controller,
          keyboardType: keyboardType,
          onChanged: onChanged,
          style: TextStyle(
            fontSize: 15,
            fontWeight: FontWeight.w400,
            height: 1.2,
            color: ClickSpiritColors.label(context),
          ),
          cursorColor: ClickSpiritColors.accent,
          decoration: ClickSpiritTheme.fieldDecoration(context),
        ),
      ],
    );
  }
}

class GlassDropdownField<T> extends StatelessWidget {
  const GlassDropdownField({
    super.key,
    required this.label,
    required this.value,
    required this.items,
    required this.onChanged,
  });

  final String label;
  final T value;
  final List<DropdownMenuItem<T>> items;
  final ValueChanged<T?> onChanged;

  @override
  Widget build(BuildContext context) {
    final dark = ClickSpiritColors.isDark(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        GlassFieldLabel(label),
        DropdownButtonFormField<T>(
          initialValue: value,
          isExpanded: true,
          borderRadius: BorderRadius.circular(ClickSpiritRadius.field),
          dropdownColor: dark ? ClickSpiritColors.cardDark : ClickSpiritColors.cardLight,
          icon: Icon(Icons.keyboard_arrow_down_rounded, color: ClickSpiritColors.secondary(context)),
          decoration: ClickSpiritTheme.fieldDecoration(context),
          style: TextStyle(
            fontSize: 15,
            fontWeight: FontWeight.w400,
            color: ClickSpiritColors.label(context),
            fontFamily: ClickSpiritTheme.fontFallback.first,
            fontFamilyFallback: ClickSpiritTheme.fontFallback,
          ),
          items: items,
          onChanged: onChanged,
        ),
      ],
    );
  }
}
