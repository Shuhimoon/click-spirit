import 'package:click_spirit/ui/glass.dart';
import 'package:click_spirit/ui/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('light theme uses the mint palette', () {
    final theme = ClickSpiritTheme.light();
    expect(theme.colorScheme.primary, const Color(0xFF4FA382));
    expect(ClickSpiritColors.accent, const Color(0xFF4FA382));
    expect(ClickSpiritColors.accentSoft, const Color(0xFFDDF0E6));
    expect(ClickSpiritColors.record, const Color(0xFFE88B7D));
    expect(theme.textTheme.bodyMedium!.color, const Color(0xFF2B463B));
  });

  test('dark theme text stays light enough to read', () {
    final color = ClickSpiritTheme.dark().textTheme.bodyMedium!.color!;
    expect(color.computeLuminance(), greaterThan(0.7));
  });

  test('corner radii are soft', () {
    expect(ClickSpiritRadius.card, 24);
    expect(ClickSpiritRadius.field, 18);
    expect(ClickSpiritRadius.dialog, 32);
  });

  Future<void> pump(WidgetTester tester, Widget child) {
    return tester.pumpWidget(MaterialApp(theme: ClickSpiritTheme.light(), home: child));
  }

  testWidgets('background and panels do not blur (cheap on phones)', (tester) async {
    await pump(tester, const GlassBackground(child: Center(child: GlassPanel(child: Text('x')))));
    expect(find.byType(ImageFiltered), findsNothing);
    expect(find.byType(BackdropFilter), findsNothing);
  });

  testWidgets('buttons are pill shaped', (tester) async {
    await pump(tester, Center(child: GlassButton(label: '開始', onPressed: () {})));
    final material = tester.widget<Material>(
      find.descendant(of: find.byType(GlassButton), matching: find.byType(Material)).first,
    );
    expect(material.shape, isA<StadiumBorder>());
  });
}
