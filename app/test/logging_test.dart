import 'dart:io';

import 'package:click_spirit/engine/channel_click_engine.dart';
import 'package:click_spirit/model/app_settings.dart';
import 'package:click_spirit/model/script.dart';
import 'package:click_spirit/model/script_library.dart';
import 'package:click_spirit/ui/home_page.dart';
import 'package:click_spirit/ui/step_list.dart';
import 'package:click_spirit/util/app_log.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fake_click_engine.dart';

/// Messages of the kept log lines at [level].
List<String> lines(LogLevel level, [String? tag]) => [
      for (final r in AppLog.recent)
        if (r.level == level && (tag == null || r.tag == tag)) r.message,
    ];

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    AppLog.clear();
    AppLog.debugEnabled = true;
  });

  Future<(FakeClickEngine, MemoryScriptLibrary)> phone(WidgetTester tester) async {
    tester.view.physicalSize = const Size(360, 640);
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
        initialScript: Script.sample()..startDelaySec = 0,
      ),
    ));
    await tester.pumpAndSettle();
    return (engine, library);
  }

  test('isProblemStatus picks out error lines', () {
    expect(isProblemStatus('無法開始：x'), isTrue);
    expect(isProblemStatus('驗證失敗：x'), isTrue);
    expect(isProblemStatus('緊急停止'), isTrue);
    expect(isProblemStatus('錄製結果無法解析'), isTrue);
    expect(isProblemStatus('執行中'), isFalse);
    expect(isProblemStatus('已停止'), isFalse);
  });

  testWidgets('開始 and 停止 write debug and info lines', (tester) async {
    await phone(tester);
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();

    expect(lines(LogLevel.debug, 'actions'), containsAllInOrder(['按開始', '按停止']));
    expect(lines(LogLevel.debug, 'home'), containsAllInOrder(['開始：2 步', '停止']));
    expect(lines(LogLevel.info, 'home'), containsAllInOrder(['狀態：執行中', '狀態：已停止']));
  });

  testWidgets('a rejected script is logged as a warning', (tester) async {
    final (engine, _) = await phone(tester);
    engine.validateResult = 'steps: empty';
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    expect(lines(LogLevel.warning, 'home'), ['狀態：驗證失敗：steps: empty']);
  });

  testWidgets('debug lines stay out when debug logging is off', (tester) async {
    AppLog.debugEnabled = false;
    await phone(tester);
    await tester.tap(find.byKey(const Key('action-start')));
    await tester.pumpAndSettle();
    expect(lines(LogLevel.debug), isEmpty);
    expect(lines(LogLevel.info, 'home'), contains('狀態：執行中'));
  });

  testWidgets('settings, library, more menu and log sheet are logged', (tester) async {
    await phone(tester);

    await tester.tap(find.byTooltip('設定'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('show-clicks-switch')));
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('腳本庫'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('library-save')));
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('action-more')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('事件紀錄'));
    await tester.pumpAndSettle();

    expect(lines(LogLevel.debug, 'home'), containsAllInOrder(['開啟設定頁', '開啟腳本庫頁', '開啟更多選單', '更多選單選擇：log']));
    expect(lines(LogLevel.info, 'settings'), ['顯示點擊位置 → false']);
    expect(lines(LogLevel.info, 'library'), ['存入目前腳本']);
    expect(lines(LogLevel.debug, 'library'), containsAllInOrder(['腳本庫有 0 個腳本', '腳本庫有 1 個腳本']));
    expect(lines(LogLevel.info, 'home'), contains('狀態：已存入腳本庫：示範腳本'));
    expect(lines(LogLevel.debug, 'log'), ['開啟事件紀錄：0 筆']);
  });

  testWidgets('a tap on the status pill is logged and opens accessibility settings', (tester) async {
    await phone(tester);
    await tester.tap(find.byKey(const Key('status-pill')));
    await tester.pumpAndSettle();
    expect(lines(LogLevel.debug, 'status'), ['點狀態列（無障礙 false）']);
    expect(lines(LogLevel.debug, 'home'), contains('開啟無障礙設定'));
  });

  testWidgets('step taps and the step menu are logged', (tester) async {
    await tester.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final edited = <int>[];
    final deleted = <int>[];
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: StepList(
          rows: [StepRow(Script.sample().steps.first)],
          selected: null,
          activeIndex: null,
          activeRepetition: 0,
          onSelect: (_) {},
          onEdit: edited.add,
          onDelete: deleted.add,
          onDuplicate: (_) {},
          onReorder: (_, __) {},
          tapToEdit: true,
        ),
      ),
    ));
    await tester.tap(find.byKey(const ValueKey('step-summary-0')));
    await tester.tap(find.byKey(const ValueKey('step-menu-0')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('刪除'));
    await tester.pumpAndSettle();
    expect(edited, [0]);
    expect(deleted, [0]);
    expect(lines(LogLevel.debug, 'steps'), ['點步驟 1（編輯）', '步驟 1 選單：delete']);
  });

  group('channel engine', () {
    const channel = MethodChannel('click_spirit/engine');
    late Directory tmp;

    setUp(() => tmp = Directory.systemTemp.createTempSync('cs_log_'));
    tearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
      tmp.deleteSync(recursive: true);
    });

    void reply(Object? Function(MethodCall call) handler) {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async => handler(call));
    }

    test('captureScreen logs success at info and failures as warnings', () async {
      final engine = ChannelClickEngine(tempDir: () async => tmp);
      reply((_) => '');
      expect(await engine.captureScreen('/ok.png'), '');
      reply((_) => '截圖太頻繁，請稍後再試');
      expect(await engine.captureScreen('/busy.png'), '截圖太頻繁，請稍後再試');
      reply((_) => throw PlatformException(code: 'E', message: 'boom'));
      expect(await engine.captureScreen('/err.png'), 'boom');

      expect(lines(LogLevel.debug, 'engine'), ['截圖到 /ok.png', '截圖到 /busy.png', '截圖到 /err.png']);
      expect(lines(LogLevel.info, 'engine'), ['截圖完成']);
      expect(lines(LogLevel.warning, 'engine'), ['截圖失敗：截圖太頻繁，請稍後再試', '截圖失敗']);
    });
  });
}
