import 'dart:convert';

import 'package:click_spirit/model/app_settings.dart';
import 'package:click_spirit/model/run_settings.dart';
import 'package:click_spirit/model/script.dart';
import 'package:click_spirit/ui/home_page.dart';
import 'package:click_spirit/ui/step_dialog.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:flutter_test/flutter_test.dart';

import 'fake_click_engine.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('checkWholeNumber', () {
    test('accepts whole numbers in range', () {
      expect(checkWholeNumber('重複次數', '3'), isNull);
      expect(checkWholeNumber('重複次數', ' 0 '), isNull);
      expect(checkWholeNumber('按住', '60000', max: 60000), isNull);
    });

    test('blank, text, negative and too big are refused with the field name', () {
      expect(checkWholeNumber('重複次數', ''), contains('重複次數'));
      expect(checkWholeNumber('重複次數', '   '), contains('空白'));
      expect(checkWholeNumber('預設間隔', 'abc'), allOf(contains('預設間隔'), contains('abc')));
      expect(checkWholeNumber('預設間隔', '1.5'), contains('整數'));
      expect(checkWholeNumber('迴圈間隔', '-1'), contains('0'));
      expect(checkWholeNumber('按住', '70000', max: 60000), contains('60000'));
    });
  });

  group('checkRunSettings', () {
    test('returns the first problem, or null when all fields are fine', () {
      expect(checkRunSettings(repeat: '1', defaultInterval: '0', loopInterval: '0', startDelay: '3'), isNull);
      expect(checkRunSettings(repeat: '', defaultInterval: '0', loopInterval: '0', startDelay: '3'), contains('重複次數'));
      expect(checkRunSettings(repeat: '1', defaultInterval: 'x', loopInterval: '0', startDelay: '3'), contains('預設間隔'));
      expect(
          checkRunSettings(repeat: '1', defaultInterval: '0', loopInterval: '-5', startDelay: '3'), contains('迴圈間隔'));
      expect(
          checkRunSettings(repeat: '1', defaultInterval: '0', loopInterval: '0', startDelay: '9999'), contains('3600'));
    });
  });

  group('home page refuses bad settings', () {
    void bigView(WidgetTester tester) {
      tester.view.physicalSize = const Size(1280, 800);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
    }

    Future<FakeClickEngine> pump(WidgetTester tester) async {
      bigView(tester);
      final engine = FakeClickEngine();
      await tester.pumpWidget(MaterialApp(
        home: HomePage(
            engine: engine, enableCursorCapture: true, enableAccessibility: false, settings: MemorySettingsStore()),
      ));
      await tester.pumpAndSettle();
      return engine;
    }

    Future<void> enter(WidgetTester tester, String key, String text) async {
      final field = find.byKey(Key(key));
      await tester.ensureVisible(field);
      await tester.enterText(field, text);
    }

    for (final bad in ['', 'abc', '-2']) {
      testWidgets('repeat "$bad" does not start', (tester) async {
        final engine = await pump(tester);
        await enter(tester, 'repeat', bad);
        await tester.tap(find.text('開始'));
        await tester.pumpAndSettle();
        expect(engine.started, isEmpty);
        expect(find.textContaining('重複次數'), findsWidgets);
      });
    }

    testWidgets('blank interval does not start', (tester) async {
      final engine = await pump(tester);
      await enter(tester, 'default-interval', '');
      await tester.tap(find.text('開始'));
      await tester.pumpAndSettle();
      expect(engine.started, isEmpty);
    });

    testWidgets('good settings start with the typed values', (tester) async {
      final engine = await pump(tester);
      await enter(tester, 'repeat', '4');
      await enter(tester, 'loop-interval', '250');
      await tester.tap(find.text('開始'));
      await tester.pumpAndSettle();
      expect(engine.started, hasLength(1));
      final json = jsonDecode(engine.started.single) as Map;
      expect(json['repeat'], 4);
      expect(json['loop_interval_ms'], 250);
    });
  });

  testWidgets('step editor refuses a hold over 60 seconds', (tester) async {
    tester.view.physicalSize = const Size(1280, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    Step? saved;
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: Builder(
          builder: (context) => TextButton(
            onPressed: () async => saved = await showStepEditor(context, engine: FakeClickEngine()),
            child: const Text('開啟'),
          ),
        ),
      ),
    ));
    await tester.tap(find.text('開啟'));
    await tester.pumpAndSettle();
    final hold = find.byKey(const Key('step-hold'));
    await tester.ensureVisible(hold);
    await tester.enterText(hold, '70000');
    await tester.tap(find.text('確定'));
    await tester.pumpAndSettle();
    expect(saved, isNull);
    expect(find.textContaining('60000'), findsWidgets);
  });
}
