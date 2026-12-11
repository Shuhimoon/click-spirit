import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';

import '../util/app_log.dart';
import 'click_engine.dart';

/// Android engine. Kotlin forwards calls to the gomobile AAR.
class ChannelClickEngine implements ClickEngine {
  /// [tempDir] is where 測試比對 keeps its screenshot for a moment; tests
  /// replace it. The default is the app cache directory.
  ChannelClickEngine({Future<Directory> Function()? tempDir}) : _tempDir = tempDir ?? getTemporaryDirectory {
    _events = _eventChannel.receiveBroadcastStream().map((raw) {
      if (raw is Map) {
        return EngineEvent.fromJson(Map<String, dynamic>.from(raw));
      }
      return const EngineEvent(kind: '', loop: 0, step: -1, message: '');
    });
  }

  static const MethodChannel _method = MethodChannel('click_spirit/engine');
  static const EventChannel _eventChannel = EventChannel('click_spirit/events');
  late final Stream<EngineEvent> _events;
  final Future<Directory> Function() _tempDir;

  @override
  Stream<EngineEvent> get events => _events;

  Future<String> _stringCall(String method, [Map<String, Object?>? args]) async {
    try {
      final value = await _method.invokeMethod<String>(method, args);
      return value ?? '';
    } on PlatformException catch (e) {
      return e.message ?? e.code;
    }
  }

  @override
  Future<String> version() => _stringCall('version');

  @override
  Future<String> sampleScript() => _stringCall('sample');

  @override
  Future<String> validate(String json) => _stringCall('validate', {'json': json});

  @override
  Future<String> start(String json) => _stringCall('start', {'json': json});

  @override
  Future<void> stop() async {
    await _method.invokeMethod<void>('stop');
  }

  @override
  Future<bool> isRunning() async {
    final value = await _method.invokeMethod<bool>('isRunning');
    return value ?? false;
  }

  @override
  Future<CursorPos?> cursorPos() async => null;

  @override
  Future<bool> accessibilityTrusted() async {
    final value = await _method.invokeMethod<bool>('accessibilityTrusted');
    return value ?? false;
  }

  @override
  Future<void> openAccessibilitySettings() async {
    await _method.invokeMethod<void>('openAccessibilitySettings');
  }

  @override
  Future<String> backendName() async => 'android';

  /// The app steps aside, the accessibility service takes a screenshot
  /// (Android 11+) in screen pixels, saves it as PNG at [path] and the app
  /// comes back. Returns '' or an error message.
  @override
  Future<String> captureScreen(String path) async {
    AppLog.d(_tag, '截圖到 $path');
    try {
      final err = await _method.invokeMethod<String>('captureScreen', {'path': path}) ?? '';
      if (err.isEmpty) {
        AppLog.i(_tag, '截圖完成');
      } else {
        AppLog.w(_tag, '截圖失敗：$err');
      }
      return err;
    } on PlatformException catch (e) {
      AppLog.w(_tag, '截圖失敗', e);
      return e.message ?? e.code;
    } on MissingPluginException catch (e) {
      AppLog.w(_tag, '此版本沒有截圖方法', e);
      return '此版本不支援截圖';
    }
  }

  static const _tag = 'engine';

  @override
  Future<void> emergencyStop() async {
    await _method.invokeMethod<void>('emergencyStop');
  }

  @override
  Future<String> setHotkey(String name) => _stringCall('setHotkey', {'name': name});

  @override
  Future<String> startRecording() => _stringCall('startRecording');

  @override
  Future<String> stopRecording() => _stringCall('stopRecording');

  @override
  Future<String> matchImage(String templatePath, double threshold, {Uint8List? screenPng}) async {
    Uint8List template;
    try {
      template = await File(templatePath).readAsBytes();
    } catch (e) {
      return matchErrorJson('無法讀取模板：$e');
    }
    var screen = screenPng;
    if (screen == null) {
      AppLog.d(_tag, '測試比對：先截取目前畫面');
      // 測試比對: look at the real screen, like a run would.
      final shot = await _captureBytes();
      if (shot.error.isNotEmpty) return matchErrorJson(shot.error);
      screen = shot.bytes;
    }
    final args = <String, Object?>{
      'template': template,
      'threshold': threshold,
      'screen': screen,
    };
    final raw = await _stringCall('matchImage', args);
    if (raw.isEmpty) return matchErrorJson('沒有回應');
    try {
      jsonDecode(raw);
      return raw;
    } catch (e) {
      AppLog.w(_tag, '比對結果不是 JSON：$raw', e);
      return matchErrorJson(raw);
    }
  }

  Future<({Uint8List? bytes, String error})> _captureBytes() async {
    File? file;
    try {
      final dir = await _tempDir();
      file = File('${dir.path}/click_spirit_match_${DateTime.now().microsecondsSinceEpoch}.png');
      final err = await captureScreen(file.path);
      if (err.isNotEmpty) return (bytes: null, error: err);
      return (bytes: await file.readAsBytes(), error: '');
    } catch (e, st) {
      AppLog.e(_tag, '讀取截圖失敗', e, st);
      return (bytes: null, error: '截圖失敗：$e');
    } finally {
      try {
        if (file != null && file.existsSync()) file.deleteSync();
      } catch (e) {
        AppLog.w(_tag, '刪除暫存截圖失敗', e);
      }
    }
  }

  @override
  Future<void> setShowClicks(bool on) async {
    try {
      await _method.invokeMethod<void>('setShowClicks', {'on': on});
    } on PlatformException {
      // An older native side without the overlay ignores the setting.
    }
  }

  @override
  Future<bool> hasClickOverlay() async {
    try {
      final value = await _method.invokeMethod<bool>('hasClickOverlay');
      return value ?? false;
    } on PlatformException {
      return false;
    } on MissingPluginException {
      return false;
    }
  }

  @override
  Future<bool> hasScreenPicker() async {
    try {
      return await _method.invokeMethod<bool>('hasScreenPicker') ?? false;
    } on PlatformException {
      return false;
    } on MissingPluginException {
      return false;
    }
  }

  /// The accessibility service adds a full-screen touchable overlay, the app
  /// moves to the back, and the reply carries screen pixels.
  @override
  Future<PickOutcome> pickOnScreen(String mode) async {
    try {
      final raw = await _method.invokeMethod<Map<Object?, Object?>>('pickOnScreen', {'mode': mode});
      return PickOutcome.fromMap(raw);
    } on PlatformException catch (e) {
      return PickOutcome.failed(e.message ?? e.code);
    } on MissingPluginException {
      return const PickOutcome.failed('此版本不支援螢幕點選');
    }
  }

  Future<bool> _boolCall(String method) async {
    try {
      return await _method.invokeMethod<bool>(method) ?? false;
    } on PlatformException {
      return false;
    } on MissingPluginException {
      return false;
    }
  }

  /// The accessibility service draws the bubble (TYPE_ACCESSIBILITY_OVERLAY).
  @override
  Future<bool> hasBubble() => _boolCall('hasBubble');

  @override
  Future<void> setBubbleVisible(bool on) async {
    try {
      await _method.invokeMethod<void>('setBubbleVisible', {'on': on});
    } on PlatformException {
      // Without the accessibility service there is no bubble.
    } on MissingPluginException {
      // Older native side.
    }
  }

  /// MediaProjection + MediaRecorder; the system asks for consent each time.
  @override
  Future<bool> hasVideoRecorder() => _boolCall('hasVideoRecorder');

  @override
  Future<String> startScreenRecording(String videoPath) => _stringCall('startScreenRecording', {'path': videoPath});

  @override
  Future<ScreenRecordingResult> stopScreenRecording() async =>
      ScreenRecordingResult.parse(await _stringCall('stopScreenRecording'));

  @override
  Future<String> videoFrame(String video, int atMs, String out, {int width = 240}) =>
      _stringCall('videoFrame', {'video': video, 'at_ms': atMs, 'out': out, 'width': width});

  @override
  Future<String> clicksToScript(List<TimedClick> clicks, String name) => _stringCall('clicksToScript', {
        'clicks': jsonEncode(clicks.map((e) => e.toJson()).toList()),
        'name': name,
      });

  @override
  void dispose() {}
}
