import 'package:click_spirit/engine/click_engine.dart';
import 'package:click_spirit/model/script.dart';
import 'package:click_spirit/ui/glass.dart';
import 'package:click_spirit/ui/step_dialog.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:flutter_test/flutter_test.dart';

import 'fake_click_engine.dart';

Finder fieldLabeled(String label) => find.descendant(
      of: find.ancestor(of: find.text(label), matching: find.byType(GlassTextField)),
      matching: find.byType(TextField),
    );

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  Future<Step? Function()> openEditor(WidgetTester tester, FakeClickEngine engine, {Step? initial}) async {
    tester.view.physicalSize = const Size(1280, 1400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    Step? saved;
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: Builder(
          builder: (context) => TextButton(
            onPressed: () async {
              saved = await showStepEditor(context, engine: engine, initial: initial);
            },
            child: const Text('開啟'),
          ),
        ),
      ),
    ));
    await tester.tap(find.text('開啟'));
    await tester.pumpAndSettle();
    return () => saved;
  }

  test('only backends with a screenshot can run image steps', () {
    expect(backendCanCapture('x11'), isTrue);
    expect(backendCanCapture('android'), isTrue);
    expect(backendCanCapture('windows'), isFalse);
    expect(backendCanCapture('darwin'), isFalse);
    expect(backendCanCapture('uinput'), isFalse);
    expect(backendCanCapture('unsupported'), isFalse);
  });

  testWidgets('image steps cannot be picked where the screen cannot be captured', (tester) async {
    final engine = FakeClickEngine()..backend = 'windows';
    await openEditor(tester, engine);
    expect(find.textContaining('不能截圖'), findsOneWidget);
    await tester.tap(find.text('找圖'));
    await tester.pumpAndSettle();
    expect(find.text('模板路徑'), findsNothing);
  });

  testWidgets('an image step loaded on such a computer shows the warning', (tester) async {
    final engine = FakeClickEngine()..backend = 'darwin';
    await openEditor(
      tester,
      engine,
      initial: Step(
        x: 0,
        y: 0,
        button: 'left',
        clicks: 1,
        intervalMs: 0,
        holdMs: 0,
        target: Target(kind: 'image', template: 'a.png', onNotFound: 'stop'),
      ),
    );
    expect(find.textContaining('不能截圖'), findsOneWidget);
    expect(find.text('模板路徑'), findsOneWidget);
  });

  testWidgets('choosing wait fills in a time limit and a zero limit is refused', (tester) async {
    final engine = FakeClickEngine()..backend = 'x11';
    final saved = await openEditor(tester, engine);
    expect(find.textContaining('不能截圖'), findsNothing);
    await tester.tap(find.text('找圖'));
    await tester.pumpAndSettle();
    await tester.enterText(fieldLabeled('模板路徑'), 'button.png');
    await tester.tap(find.text('略過'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('等待').last);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(fieldLabeled('逾時（毫秒）')).controller!.text, '10000');

    await tester.enterText(fieldLabeled('逾時（毫秒）'), '0');
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(saved(), isNull);
    expect(find.textContaining('等待'), findsWidgets);
    expect(find.textContaining('逾時要大於 0'), findsOneWidget);
  });
}
