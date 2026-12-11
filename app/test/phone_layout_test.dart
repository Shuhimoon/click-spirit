import 'dart:convert';

import 'package:click_spirit/model/app_settings.dart';
import 'package:click_spirit/model/script.dart';
import 'package:click_spirit/model/script_library.dart';
import 'package:click_spirit/ui/home_page.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:flutter_test/flutter_test.dart';

import 'fake_click_engine.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  const phones = [Size(360, 640), Size(412, 915)];

  Future<(FakeClickEngine, MemoryScriptLibrary)> phone(WidgetTester tester, Size size, {Script? script}) async {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final engine = FakeClickEngine();
    final library = MemoryScriptLibrary();
    await tester.pumpWidget(MaterialApp(
      home: HomePage(
        engine: engine,
        enableCursorCapture: false,
        enableAccessibility: true,
        settings: MemorySettingsStore(),
        library: library,
        initialScript: script,
      ),
    ));
    await tester.pumpAndSettle();
    return (engine, library);
  }

  void expectOnScreen(WidgetTester tester, Finder finder, Size size) {
    expect(finder, findsOneWidget);
    final rect = tester.getRect(finder);
    expect(rect.top, greaterThanOrEqualTo(0));
    expect(rect.bottom, lessThanOrEqualTo(size.height));
    expect(rect.left, greaterThanOrEqualTo(0));
    expect(rect.right, lessThanOrEqualTo(size.width));
  }

  for (final size in phones) {
    final tag = '${size.width.toInt()}x${size.height.toInt()}';

    testWidgets('$tag: 開始 is on screen without scrolling', (tester) async {
      await phone(tester, size);
      expectOnScreen(tester, find.byKey(const Key('action-start')), size);
      expectOnScreen(tester, find.byKey(const Key('action-record')), size);
      expectOnScreen(tester, find.byKey(const Key('action-more')), size);
    });

    testWidgets('$tag: 開始 stays on screen with 30 steps', (tester) async {
      final script = Script.sample()
        ..steps = [
          for (var i = 0; i < 30; i++) Step(x: i * 10, y: i * 20, button: 'left', clicks: 1, intervalMs: 50, holdMs: 0),
        ];
      await phone(tester, size, script: script);
      expectOnScreen(tester, find.byKey(const Key('action-start')), size);
    });
  }

  testWidgets('設定 page edits the start delay used by 開始', (tester) async {
    final (engine, _) = await phone(tester, const Size(360, 640));
    expect(find.byKey(const Key('start-delay')), findsNothing);

    await tester.tap(find.byTooltip('設定'));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('start-delay')), findsOneWidget);
    expect(find.byKey(const Key('show-clicks-switch')), findsOneWidget);
    expect(find.byKey(const Key('show-bubble-switch')), findsOneWidget);
    // Android has no emergency hotkey field.
    expect(find.text('緊急停止熱鍵'), findsNothing);

    await tester.enterText(find.byKey(const Key('start-delay')), '0');
    await tester.pageBack();
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    final sent = jsonDecode(engine.started.single) as Map<String, dynamic>;
    expect(sent['start_delay_s'], 0);
  });

  testWidgets('腳本庫 page saves the current script', (tester) async {
    final (_, library) = await phone(tester, const Size(360, 640));
    await tester.tap(find.byTooltip('腳本庫'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('library-save')));
    await tester.pumpAndSettle();
    expect(await library.list(), hasLength(1));
    expect(find.text('示範腳本'), findsWidgets);
  });

  testWidgets('the big button turns into 停止 while running and stops the engine', (tester) async {
    final (engine, _) = await phone(tester, const Size(360, 640));
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    expect(
      find.descendant(of: find.byKey(const Key('action-start')), matching: find.text('停止')),
      findsOneWidget,
    );
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    expect(engine.stopCalls, 1);
    expect(
      find.descendant(of: find.byKey(const Key('action-start')), matching: find.text('開始')),
      findsOneWidget,
    );
  });

  testWidgets('the more menu holds video recording and the event log', (tester) async {
    await phone(tester, const Size(360, 640));
    await tester.tap(find.byKey(const Key('action-more')));
    await tester.pumpAndSettle();
    expect(find.text('錄影轉腳本'), findsOneWidget);
    expect(find.text('事件紀錄'), findsOneWidget);

    await tester.tap(find.text('事件紀錄'));
    await tester.pumpAndSettle();
    expect(find.text('尚無事件'), findsOneWidget);
  });

  testWidgets('a tap on a step opens the editor on phones', (tester) async {
    await phone(tester, const Size(360, 640));
    await tester.tap(find.byKey(const ValueKey('step-summary-0')));
    await tester.pumpAndSettle();
    expect(find.text('確定'), findsOneWidget);
  });

  testWidgets('the status pill shows the accessibility state', (tester) async {
    await phone(tester, const Size(360, 640));
    expect(find.textContaining('無障礙服務未啟用'), findsOneWidget);
  });
}
