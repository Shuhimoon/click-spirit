import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart' hide Step;
import 'package:path_provider/path_provider.dart';

import '../engine/click_engine.dart';
import '../model/app_settings.dart';
import '../model/run_settings.dart';
import '../model/script.dart';
import '../model/script_library.dart';
import 'glass.dart';
import 'home/action_bar.dart';
import 'home/status_pill.dart';
import 'library_page.dart';
import 'log_sheet.dart';
import 'markers.dart';
import 'settings_page.dart';
import 'step_dialog.dart';
import 'step_list.dart';
import 'theme.dart';
import 'video_review_page.dart';
import '../util/app_log.dart';

class HomePage extends StatefulWidget {
  const HomePage({
    super.key,
    required this.engine,
    required this.enableCursorCapture,
    required this.enableAccessibility,
    this.settings,
    this.initialScript,
    this.library,
  });

  /// 腳本庫. Null stores scripts as JSON files in the app support directory.
  final ScriptLibrary? library;

  /// Script shown at launch. Null shows the built-in sample.
  final Script? initialScript;

  final ClickEngine engine;
  final bool enableCursorCapture;
  final bool enableAccessibility;

  /// Where preferences such as 顯示點擊位置 are kept. Null uses a JSON file
  /// in the app support directory.
  final SettingsStore? settings;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> with WidgetsBindingObserver {
  final _name = TextEditingController();
  final _repeat = TextEditingController();
  final _defaultInterval = TextEditingController();
  final _loopInterval = TextEditingController();
  final _startDelay = TextEditingController();
  final _hotkey = TextEditingController(text: 'F12');
  final _logScroll = ScrollController();
  final List<StepRow> _rows = [];
  final List<EngineEvent> _log = [];

  StreamSubscription<EngineEvent>? _sub;
  int? _selected;
  int? _activeStep;
  int _activeRepetition = 0;
  bool _running = false;

  /// Legacy `start_delay_ms` from an opened file, kept as is on save.
  int _legacyDelayMs = 0;

  /// Seconds left in the start countdown, or null when not counting.
  int? _countdown;
  bool _recording = false;
  bool _logOpen = true;
  bool _sawEmergency = false;
  bool? _a11y;
  String _statusText = '就緒';

  /// The status line. Every change is logged: problems as warnings, the rest
  /// as info, so the log tells what happened without the screen.
  String get _status => _statusText;
  set _status(String value) {
    if (value == _statusText) return;
    _statusText = value;
    if (isProblemStatus(value)) {
      AppLog.w(_tag, '狀態：$value');
    } else {
      AppLog.i(_tag, '狀態：$value');
    }
  }

  static const _tag = 'home';
  String _backend = '';
  int _captureGen = 0;
  late final SettingsStore _store = widget.settings ?? FileSettingsStore();
  bool _showClicks = true;
  bool _hasOverlay = false;
  late final ScriptLibrary _library = widget.library ?? FileScriptLibrary();
  AppSettings _settings = const AppSettings();
  List<LibraryEntry> _entries = const [];
  bool _hasBubble = false;
  bool _hasVideo = false;
  bool _screenRecording = false;
  DateTime? _screenStartedAt;
  ClickMark? _lastClick;
  int _clickSerial = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _apply(widget.initialScript ?? Script.sample());
    _sub = widget.engine.events.listen(_onEvent);
    _loadBackend();
    _loadSettings();
    if (widget.enableAccessibility) {
      _refreshA11y();
    }
  }

  Future<void> _loadBackend() async {
    AppLog.d(_tag, '載入後端名稱');
    try {
      final name = await widget.engine.backendName();
      if (!mounted) return;
      setState(() => _backend = name);
    } catch (e) {
      AppLog.w(_tag, '讀不到後端名稱', e);
    }
  }

  Future<void> _loadSettings() async {
    AppLog.d(_tag, '載入設定');
    final settings = await _store.load();
    var overlay = false;
    var bubble = false;
    var video = false;
    try {
      overlay = await widget.engine.hasClickOverlay();
      bubble = await widget.engine.hasBubble();
      video = await widget.engine.hasVideoRecorder();
    } catch (e) {
      AppLog.w(_tag, '無法查詢浮層、小浮窗或錄影功能，先當作沒有', e);
    }
    if (!mounted) return;
    setState(() {
      _settings = settings;
      _showClicks = settings.showClicks;
      _hasOverlay = overlay;
      _hasBubble = bubble;
      _hasVideo = video;
    });
    await widget.engine.setShowClicks(settings.showClicks);
    if (bubble && settings.showBubble) await widget.engine.setBubbleVisible(true);
    await _refreshLibrary();
  }

  Future<void> _saveSettings(AppSettings next) async {
    setState(() => _settings = next);
    try {
      await _store.save(next);
    } catch (e, st) {
      AppLog.e(_tag, '設定存檔失敗', e, st);
      if (mounted) setState(() => _status = '設定沒有存起來，下次開啟會恢復原狀：$e');
    }
  }

  Future<void> _setShowClicks(bool on) async {
    AppLog.d(_tag, '顯示點擊位置 → $on');
    setState(() {
      _showClicks = on;
      if (!on) _lastClick = null;
    });
    await widget.engine.setShowClicks(on);
    await _saveSettings(_settings.copyWith(showClicks: on));
  }

  Future<void> _setShowBubble(bool on) async {
    AppLog.d(_tag, '顯示小浮窗 → $on');
    await widget.engine.setBubbleVisible(on);
    await _saveSettings(_settings.copyWith(showBubble: on));
    if (!mounted) return;
    setState(() {
      if (on && widget.enableAccessibility && _a11y != true) {
        _status = '小浮窗會在啟用無障礙服務後出現';
      } else {
        _status = on ? '小浮窗已顯示' : '小浮窗已隱藏';
      }
    });
  }

  Future<void> _refreshLibrary() async {
    AppLog.d(_tag, '重新讀取腳本庫');
    final list = await _library.list();
    if (!mounted) return;
    setState(() => _entries = list);
  }

  Future<String?> _saveToLibrary(Script script, {String? status}) async {
    AppLog.d(_tag, '存入腳本庫：${script.name}（${script.steps.length} 步）');
    try {
      final id = await _library.save(script);
      await _refreshLibrary();
      if (mounted && status != null) setState(() => _status = status);
      return id;
    } catch (e, st) {
      AppLog.e(_tag, '存入腳本庫失敗', e, st);
      if (mounted) setState(() => _status = '無法存入腳本庫：$e');
      return null;
    }
  }

  /// Saves the editor's script to the library after checking the fields.
  Future<String?> _saveCurrentToLibrary() async {
    final problem = _settingsProblem();
    if (problem != null) {
      setState(() => _status = '無法存入腳本庫：$problem');
      return null;
    }
    final script = _current();
    return _saveToLibrary(script, status: '已存入腳本庫：${script.name}');
  }

  Future<void> _openFromLibrary(LibraryEntry entry) async {
    AppLog.d(_tag, '從腳本庫開啟：${entry.id}');
    final script = await _library.load(entry.id);
    if (!mounted) return;
    setState(() {
      if (script == null) {
        _status = '無法開啟「${entry.name}」';
      } else {
        _apply(script);
        _status = '已開啟「${entry.name}」';
      }
    });
  }

  Future<void> _setDefault(LibraryEntry entry) async {
    AppLog.d(_tag, '設為預設腳本：${entry.id}');
    await _saveSettings(_settings.copyWith(defaultScript: entry.id));
    if (!mounted) return;
    setState(() => _status = '預設腳本：${entry.name}（小浮窗的「開始腳本」會執行它）');
  }

  Future<void> _deleteFromLibrary(LibraryEntry entry) async {
    AppLog.d(_tag, '從腳本庫刪除：${entry.id}');
    try {
      await _library.delete(entry.id);
    } catch (e, st) {
      AppLog.e(_tag, '刪除腳本失敗：${entry.id}', e, st);
      await _refreshLibrary();
      if (mounted) setState(() => _status = '無法刪除「${entry.name}」：$e');
      return;
    }
    if (_settings.defaultScript == entry.id) await _saveSettings(_settings.copyWith(defaultScript: ''));
    await _refreshLibrary();
    if (!mounted) return;
    setState(() => _status = '已刪除「${entry.name}」');
  }

  /// Floating bubble buttons (also used by tests through `bubble` events).
  Future<void> _onBubble(String action) async {
    AppLog.d(_tag, '小浮窗按鈕：$action');
    switch (action) {
      case 'record':
        if (_recording) {
          await _stopRecording();
        } else if (!_running && !_screenRecording) {
          await _startRecording();
        }
      case 'start':
        await _runDefault();
      case 'stop':
        await _stop();
    }
  }

  /// 開始腳本 from the bubble: loads the default script and starts it (with
  /// its start delay).
  Future<void> _runDefault() async {
    AppLog.d(_tag, '執行預設腳本：${_settings.defaultScript}');
    if (_running || _recording || _screenRecording) return;
    final id = _settings.defaultScript;
    if (id.isEmpty) {
      setState(() => _status = '尚未設定預設腳本：在腳本庫按「設為預設」');
      return;
    }
    final script = await _library.load(id);
    if (!mounted) return;
    if (script == null) {
      setState(() => _status = '找不到預設腳本，請重新設定');
      return;
    }
    setState(() => _apply(script));
    await _start();
  }

  Future<void> _startVideo() async {
    AppLog.d(_tag, '開始錄影轉腳本');
    final now = DateTime.now();
    String two(int v) => v.toString().padLeft(2, '0');
    final stamp = '${now.year}${two(now.month)}${two(now.day)}-${two(now.hour)}${two(now.minute)}${two(now.second)}';
    var path = '';
    if (_hasVideo) {
      try {
        final base = await _documentsDir() ?? (await getApplicationSupportDirectory()).path;
        final dir = Directory('$base${Platform.pathSeparator}click-spirit-recordings');
        await dir.create(recursive: true);
        path = '${dir.path}${Platform.pathSeparator}錄影-$stamp.mp4';
      } catch (e) {
        // Without a folder the engine still records the click positions.
        AppLog.w(_tag, '無法建立錄影資料夾，只記錄點擊位置', e);
      }
    }
    final err = await widget.engine.startScreenRecording(path);
    if (!mounted) return;
    setState(() {
      if (err.isNotEmpty) {
        _status = '無法開始錄影：$err';
      } else {
        _screenRecording = true;
        _screenStartedAt = DateTime.now();
        _status = path.isEmpty ? '錄影中（只記錄點擊位置與時間，沒有錄影後端）' : '錄影中：點擊畫面上的目標，完成後按「停止錄影」';
      }
    });
  }

  Future<void> _stopVideo() async {
    AppLog.d(_tag, '停止錄影轉腳本');
    final stoppedAt = DateTime.now();
    final raw = await widget.engine.stopScreenRecording();
    if (!mounted) return;
    final started = _screenStartedAt;
    final result = started == null ? raw : dropStopClick(raw, stoppedAt.difference(started).inMilliseconds);
    setState(() => _screenRecording = false);
    if (result.error.isNotEmpty && result.clicks.isEmpty) {
      setState(() => _status = '錄影失敗：${result.error}');
      return;
    }
    final script = await showVideoReview(
      context,
      engine: widget.engine,
      recording: result,
      name: timestampName('錄影', DateTime.now()),
    );
    if (!mounted) return;
    if (script == null) {
      setState(() => _status = result.hasVideo ? '已取消；影片保留在 ${result.video}' : '已取消錄影轉腳本');
      return;
    }
    setState(() => _apply(script));
    await _saveToLibrary(
      script,
      status: result.hasVideo ? '已存成腳本「${script.name}」，影片：${result.video}' : '已存成腳本「${script.name}」',
    );
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _captureGen++;
    _sub?.cancel();
    widget.engine.dispose();
    _name.dispose();
    _repeat.dispose();
    _defaultInterval.dispose();
    _loopInterval.dispose();
    _startDelay.dispose();
    _hotkey.dispose();
    _logScroll.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      _refreshA11y();
    }
  }

  void _apply(Script script) {
    AppLog.d(_tag, '套用腳本：${script.name}（${script.steps.length} 步）');
    _name.text = script.name;
    _repeat.text = '${script.repeat}';
    _defaultInterval.text = '${script.defaultIntervalMs}';
    _loopInterval.text = '${script.loopIntervalMs}';
    _startDelay.text = '${script.effectiveStartDelaySec}';
    _legacyDelayMs = script.startDelayMs;
    _hotkey.text = script.emergencyHotkey.isEmpty ? 'F12' : script.emergencyHotkey;
    _rows
      ..clear()
      ..addAll(script.steps.map(StepRow.new));
    _selected = null;
    _activeStep = null;
  }

  Script _current() {
    return Script(
      version: 1,
      name: _name.text.trim().isEmpty ? '未命名' : _name.text.trim(),
      steps: _rows.map((row) => row.step).toList(),
      repeat: _readInt(_repeat),
      defaultIntervalMs: _readInt(_defaultInterval),
      loopIntervalMs: _readInt(_loopInterval),
      startDelayMs: _legacyDelayMs,
      startDelaySec: _readInt(_startDelay),
      emergencyHotkey: _hotkey.text.trim(),
    );
  }

  int _readInt(TextEditingController controller) {
    return int.tryParse(controller.text.trim()) ?? 0;
  }

  /// First problem in the run settings fields, or null. Shown in the status
  /// line so a blank or mistyped field never becomes "repeat forever, 0 ms".
  String? _settingsProblem() => checkRunSettings(
        repeat: _repeat.text,
        defaultInterval: _defaultInterval.text,
        loopInterval: _loopInterval.text,
        startDelay: _startDelay.text,
      );

  void _onEvent(EngineEvent ev) {
    AppLog.d(_tag, '引擎事件：${ev.kind} 迴圈 ${ev.loop} 步驟 ${ev.step} ${ev.message}');
    if (!mounted) return;
    setState(() {
      _log.add(ev);
      if (_log.length > 200) {
        _log.removeRange(0, _log.length - 200);
      }
      if (ev.kind != 'countdown') _countdown = null;
      switch (ev.kind) {
        case 'countdown':
          _running = true;
          _countdown = ev.remaining;
          _status = '${ev.remaining} 秒後開始（按「停止」或緊急熱鍵取消）';
        case 'started':
          _running = true;
          _sawEmergency = false;
          _activeStep = null;
          _lastClick = null;
          _status = '執行中';
        case 'click':
          _running = true;
          if (ev.step >= 0 && ev.step < _rows.length) {
            _activeStep = ev.step;
            _activeRepetition = ev.repetition;
            final total = ev.repeats > 0 ? ev.repeats : _rows[ev.step].step.effectiveRepeat;
            _lastClick = ClickMark(
              x: ev.x,
              y: ev.y,
              step: ev.step,
              repetition: ev.repetition,
              repeats: total,
              serial: ++_clickSerial,
            );
            _status = '執行中：${clickLabel(ev.step, ev.repetition, total)} · 點在 (${ev.x}, ${ev.y})';
          }
        case 'step':
          _running = true;
          if (ev.step >= 0 && ev.step < _rows.length) {
            _activeStep = ev.step;
            _activeRepetition = ev.repetition;
            final total = _rows[ev.step].step.effectiveRepeat;
            _status = '執行中：步驟 ${ev.step + 1}，第 ${ev.repetition + 1}/$total 次';
          } else {
            _status = '執行中';
          }
        case 'finished':
          _running = false;
          _activeStep = null;
          _status = '執行完成';
        case 'stopped':
          _running = false;
          _activeStep = null;
          if (!_sawEmergency) _status = '已停止';
        case 'emergency_stop':
          _running = false;
          _sawEmergency = true;
          _activeStep = null;
          _status = '緊急停止';
        case 'error':
          _running = false;
          _activeStep = null;
          _status = ev.message.isEmpty ? '錯誤' : ev.message;
        case 'bubble':
          // Handled below, outside setState.
          break;
        default:
          break;
      }
    });
    _scrollLog();
    if (ev.kind == 'bubble') _onBubble(ev.message);
  }

  void _scrollLog() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_logScroll.hasClients) return;
      _logScroll.jumpTo(_logScroll.position.maxScrollExtent);
    });
  }

  Future<void> _refreshA11y() async {
    AppLog.d(_tag, '讀取無障礙服務狀態');
    if (!widget.enableAccessibility) return;
    try {
      final ok = await widget.engine.accessibilityTrusted();
      if (!mounted) return;
      final wasOff = _a11y != true;
      setState(() => _a11y = ok);
      // The bubble needs the accessibility service: show it once the user
      // has turned the service on (it may have been off at launch).
      if (ok && wasOff && _hasBubble && _settings.showBubble) {
        await widget.engine.setBubbleVisible(true);
      }
    } catch (e) {
      AppLog.w(_tag, '查不到無障礙服務狀態，當作未啟用', e);
      if (!mounted) return;
      setState(() => _a11y = false);
    }
  }

  Future<String?> _documentsDir() async {
    try {
      final dir = await getApplicationDocumentsDirectory();
      return dir.path;
    } catch (e) {
      AppLog.w(_tag, '找不到文件資料夾，檔案對話框從預設位置開始', e);
      return null;
    }
  }

  Future<void> _open() async {
    AppLog.d(_tag, '從檔案開啟腳本');
    final initial = await _documentsDir();
    if (!mounted) return;
    final file = await openFile(
      acceptedTypeGroups: const [
        XTypeGroup(label: 'JSON', extensions: ['json']),
      ],
      initialDirectory: initial,
    );
    if (file == null || !mounted) return;
    try {
      final text = await file.readAsString();
      final script = Script.fromJson(jsonDecode(text) as Map<String, dynamic>);
      if (!mounted) return;
      setState(() {
        _apply(script);
        _status = '已開啟 ${file.name}';
      });
    } catch (e, st) {
      AppLog.e(_tag, '開啟腳本檔案失敗', e, st);
      if (!mounted) return;
      setState(() => _status = '無法開啟：$e');
    }
  }

  Future<void> _save() async {
    AppLog.d(_tag, '儲存腳本成檔案');
    final problem = _settingsProblem();
    if (problem != null) {
      setState(() => _status = '無法儲存：$problem');
      return;
    }
    final script = _current();
    final initial = await _documentsDir();
    if (!mounted) return;
    final suggested = script.name.endsWith('.json') ? script.name : '${script.name}.json';
    final loc = await getSaveLocation(
      suggestedName: suggested,
      initialDirectory: initial,
      acceptedTypeGroups: const [
        XTypeGroup(label: 'JSON', extensions: ['json']),
      ],
    );
    if (loc == null || !mounted) return;
    try {
      final text = '${const JsonEncoder.withIndent('  ').convert(script.toJson())}\n';
      final data = Uint8List.fromList(utf8.encode(text));
      final out = XFile.fromData(data, name: suggested, mimeType: 'application/json');
      await out.saveTo(loc.path);
      if (!mounted) return;
      setState(() => _status = '已儲存 ${loc.path}');
    } catch (e, st) {
      AppLog.e(_tag, '儲存腳本檔案失敗', e, st);
      if (!mounted) return;
      setState(() => _status = '無法儲存：$e');
    }
  }

  /// Numbered markers of every step except [skip], for the editor previews.
  List<StepMarker> _markersExcept(int? skip) {
    final steps = _rows.map((row) => row.step).toList();
    return markersOf(steps).where((m) => m.number - 1 != skip).toList();
  }

  Future<void> _add() async {
    AppLog.d(_tag, '新增步驟');
    final step = await showStepEditor(
      context,
      engine: widget.engine,
      number: _rows.length + 1,
      others: _markersExcept(null),
    );
    if (step == null || !mounted) return;
    setState(() => _rows.add(StepRow(step)));
  }

  Future<void> _edit(int index) async {
    AppLog.d(_tag, '編輯步驟 ${index + 1}');
    final step = await showStepEditor(
      context,
      initial: _rows[index].step,
      engine: widget.engine,
      number: index + 1,
      others: _markersExcept(index),
    );
    if (step == null || !mounted) return;
    setState(() => _rows[index].step = step);
  }

  void _delete(int index) {
    AppLog.d(_tag, '刪除步驟 ${index + 1}');
    setState(() {
      _rows.removeAt(index);
      if (_selected != null) {
        if (_selected == index) {
          _selected = null;
        } else if (_selected! > index) {
          _selected = _selected! - 1;
        }
      }
      if (_activeStep != null) {
        if (_activeStep == index) {
          _activeStep = null;
        } else if (_activeStep! > index) {
          _activeStep = _activeStep! - 1;
        }
      }
    });
  }

  void _duplicate(int index) {
    AppLog.d(_tag, '複製步驟 ${index + 1}');
    setState(() => _rows.insert(index + 1, StepRow(_rows[index].step.copy())));
  }

  void _reorder(int oldIndex, int newIndex) {
    AppLog.d(_tag, '移動步驟 ${oldIndex + 1} → ${newIndex + 1}');
    setState(() {
      final row = _rows.removeAt(oldIndex);
      _rows.insert(newIndex, row);
      _selected = _selected == null ? null : shiftAfterReorder(_selected!, oldIndex, newIndex);
      _activeStep = _activeStep == null ? null : shiftAfterReorder(_activeStep!, oldIndex, newIndex);
    });
  }

  Future<void> _start() async {
    AppLog.d(_tag, '開始：${_rows.length} 步');
    final problem = _settingsProblem();
    if (problem != null) {
      AppLog.w(_tag, '設定有誤，不開始：$problem');
      setState(() => _status = problem);
      return;
    }
    final script = _current();
    final raw = jsonEncode(script.toJson());
    final invalid = await widget.engine.validate(raw);
    if (!mounted) return;
    if (invalid.isNotEmpty) {
      setState(() => _status = '驗證失敗：$invalid');
      return;
    }
    final hotkeyError = await widget.engine.setHotkey(script.emergencyHotkey);
    if (!mounted) return;
    if (hotkeyError.isNotEmpty && widget.enableCursorCapture) {
      setState(() => _status = '無法設定熱鍵：$hotkeyError');
      return;
    }
    final err = await widget.engine.start(raw);
    if (!mounted) return;
    setState(() {
      if (err.isNotEmpty) {
        _running = false;
        _status = '無法開始：$err';
      } else {
        _running = true;
        _sawEmergency = false;
        _status = hotkeyError.isEmpty ? '執行中' : '執行中（$hotkeyError）';
      }
    });
  }

  Future<void> _stop() async {
    AppLog.d(_tag, '停止');
    await widget.engine.stop();
    if (!mounted) return;
    setState(() {
      _countdown = null;
      _running = false;
      _sawEmergency = false;
      _activeStep = null;
      _status = '已停止';
    });
  }

  Future<void> _emergency() async {
    AppLog.d(_tag, '緊急停止');
    await widget.engine.emergencyStop();
    if (!mounted) return;
    setState(() {
      _running = false;
      _sawEmergency = true;
      _activeStep = null;
      _status = '緊急停止';
    });
  }

  Future<void> _startRecording() async {
    AppLog.d(_tag, '開始錄製');
    final raw = await widget.engine.startRecording();
    if (!mounted) return;
    final err = payloadError(raw);
    setState(() {
      if (err != null) {
        _recording = false;
        _status = '無法錄製：$err';
      } else {
        _recording = true;
        _status = '錄製中';
      }
    });
  }

  Future<void> _stopRecording() async {
    AppLog.d(_tag, '停止錄製');
    final raw = await widget.engine.stopRecording();
    if (!mounted) return;
    final err = payloadError(raw);
    if (err != null) {
      setState(() {
        _recording = false;
        _status = '無法停止錄製：$err';
      });
      return;
    }
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! Map) throw const FormatException('不是腳本');
      final script = Script.fromJson(Map<String, dynamic>.from(decoded));
      if (script.steps.isEmpty) {
        setState(() {
          _recording = false;
          _status = '錄製結果沒有步驟';
        });
        return;
      }
      final name = timestampName('錄製', DateTime.now());
      setState(() {
        _apply(script);
        _name.text = name;
        _recording = false;
        _status = '已載入錄製腳本';
      });
      // Every recording becomes a new script in the 腳本庫.
      await _saveToLibrary(_current(), status: '已錄製並存入腳本庫：$name');
    } catch (e, st) {
      AppLog.e(_tag, '錄製結果無法解析', e, st);
      setState(() {
        _recording = false;
        _status = '錄製結果無法解析：$e';
      });
    }
  }

  Future<void> _capture() async {
    AppLog.d(_tag, '擷取座標');
    final gen = ++_captureGen;
    for (var sec = 3; sec >= 1; sec--) {
      if (!mounted || gen != _captureGen) return;
      setState(() => _status = '請把游標移到目標上，$sec 秒後擷取');
      await Future<void>.delayed(const Duration(seconds: 1));
    }
    if (!mounted || gen != _captureGen) return;
    final pos = await widget.engine.cursorPos();
    if (!mounted || gen != _captureGen) return;
    if (pos == null) {
      setState(() => _status = '此平台不支援座標擷取');
      return;
    }
    setState(() {
      final index = _selected;
      if (index != null && index >= 0 && index < _rows.length && _rows[index].step.kindOrPoint == 'point') {
        _rows[index].step = _rows[index].step.copyWith(x: pos.x, y: pos.y);
        _status = '已更新步驟 ${index + 1}：${pos.x}, ${pos.y}';
      } else {
        _rows.add(StepRow(Step(
          x: pos.x,
          y: pos.y,
          button: 'left',
          clicks: 1,
          intervalMs: 0,
          holdMs: 0,
        )));
        _status = '已新增步驟：${pos.x}, ${pos.y}';
      }
    });
  }

  Future<void> _openA11y() async {
    AppLog.d(_tag, '開啟無障礙設定');
    await widget.engine.openAccessibilitySettings();
    await _refreshA11y();
  }

  @override
  Widget build(BuildContext context) {
    final wide = MediaQuery.sizeOf(context).width >= 700;
    return GlassBackground(
      child: Scaffold(
        backgroundColor: Colors.transparent,
        appBar: wide ? _wideAppBar() : _phoneAppBar(),
        body: LayoutBuilder(
          builder: (context, constraints) {
            final pad = wide ? 24.0 : 16.0;
            final bottom = MediaQuery.paddingOf(context).bottom + (wide ? 16 : 12);
            return Padding(
              padding: EdgeInsets.fromLTRB(pad, wide ? 12 : 4, pad, bottom),
              child: Stack(
                children: [
                  Positioned.fill(child: wide ? _wideLayout() : _phoneLayout()),
                  if (_countdown != null) Positioned.fill(child: _countdownCard(_countdown!)),
                ],
              ),
            );
          },
        ),
      ),
    );
  }

  PreferredSizeWidget _wideAppBar() {
    return AppBar(
      forceMaterialTransparency: true,
      title: const Text('點擊精靈'),
      actions: [
        IconButton(tooltip: '開啟', onPressed: _open, icon: const Icon(Icons.folder_open_rounded)),
        IconButton(tooltip: '儲存', onPressed: _save, icon: const Icon(Icons.save_rounded)),
        IconButton(
          tooltip: '新增步驟',
          onPressed: _running ? null : _add,
          icon: const Icon(Icons.add_rounded),
        ),
        const SizedBox(width: 8),
      ],
    );
  }

  PreferredSizeWidget _phoneAppBar() {
    final secondary = ClickSpiritColors.secondary(context);
    Widget round(String tooltip, IconData icon, VoidCallback onPressed) {
      return Padding(
        padding: const EdgeInsets.only(left: 8),
        child: IconButton.filledTonal(
          tooltip: tooltip,
          onPressed: onPressed,
          style: IconButton.styleFrom(
            backgroundColor: ClickSpiritColors.card(context).withValues(alpha: 0.9),
            foregroundColor: ClickSpiritColors.accent,
            fixedSize: const Size(46, 46),
          ),
          icon: Icon(icon),
        ),
      );
    }

    return AppBar(
      forceMaterialTransparency: true,
      toolbarHeight: 68,
      titleSpacing: 20,
      title: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          ValueListenableBuilder<TextEditingValue>(
            valueListenable: _name,
            builder: (context, value, _) => Text(
              value.text.isEmpty ? '未命名腳本' : value.text,
              key: const Key('phone-script-name'),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(fontSize: 13, fontWeight: FontWeight.w500, color: secondary),
            ),
          ),
          const Text('點擊精靈', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700, letterSpacing: -0.4)),
        ],
      ),
      actions: [
        round('腳本庫', Icons.library_books_rounded, _openLibraryPage),
        round('設定', Icons.tune_rounded, _openSettingsPage),
        const SizedBox(width: 16),
      ],
    );
  }

  Widget _wideLayout() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _statusCard(),
        const SizedBox(height: 14),
        Expanded(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(flex: 5, child: _settingsPanel()),
              const SizedBox(width: 16),
              Expanded(flex: 6, child: _stepPanel()),
            ],
          ),
        ),
        const SizedBox(height: 14),
        _controlBar(),
        const SizedBox(height: 14),
        _logPane(),
      ],
    );
  }

  /// Phones: status, the step list and a bottom bar with 開始 that never
  /// scrolls away. Settings and 腳本庫 open as their own pages.
  Widget _phoneLayout() {
    final secondary = ClickSpiritColors.secondary(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        StatusPill(
          status: _status,
          color: _statusColor(),
          a11y: _a11y,
          showA11y: widget.enableAccessibility,
          onOpenA11y: _openA11y,
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(6, 16, 6, 4),
          child: Row(
            children: [
              Text(
                '步驟',
                style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700, color: ClickSpiritColors.label(context)),
              ),
              const SizedBox(width: 8),
              _countBadge(),
              const Spacer(),
              if (_rows.length > 1) Text('長按可拖曳排序', style: TextStyle(fontSize: 12, color: secondary)),
            ],
          ),
        ),
        Expanded(
          child: StepList(
            rows: _rows,
            selected: _selected,
            activeIndex: _activeStep,
            activeRepetition: _activeRepetition,
            onSelect: (index) => setState(() => _selected = index),
            onEdit: _edit,
            onDelete: _delete,
            onDuplicate: _duplicate,
            onReorder: _reorder,
            tapToEdit: !widget.enableCursorCapture,
            footer: _addStepButton(),
          ),
        ),
        const SizedBox(height: 8),
        ActionBar(
          running: _running,
          recording: _recording,
          busy: _recording || _screenRecording,
          onStart: _start,
          onStop: _stop,
          onToggleRecord: _recording ? _stopRecording : _startRecording,
          onMore: _openMore,
        ),
      ],
    );
  }

  Widget _addStepButton() {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: OutlinedButton.icon(
        key: const Key('add-step'),
        onPressed: _running ? null : _add,
        style: OutlinedButton.styleFrom(
          minimumSize: const Size.fromHeight(52),
          shape: const StadiumBorder(),
          side: BorderSide(color: ClickSpiritColors.accent.withValues(alpha: 0.45), width: 1.5),
          foregroundColor: ClickSpiritColors.accent,
        ),
        icon: const Icon(Icons.add_rounded),
        label: const Text('新增步驟', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
      ),
    );
  }

  Widget _countBadge() {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 2),
      decoration: BoxDecoration(
        color: ClickSpiritColors.accent.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        '${_rows.length}',
        style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w700, height: 1.2, color: ClickSpiritColors.accent),
      ),
    );
  }

  ScriptSettingsFields _fields({List<Widget> extra = const []}) {
    return ScriptSettingsFields(
      name: _name,
      repeat: _repeat,
      defaultInterval: _defaultInterval,
      loopInterval: _loopInterval,
      startDelay: _startDelay,
      hotkey: _hotkey,
      showHotkey: !widget.enableAccessibility,
      extra: extra,
    );
  }

  Future<void> _openSettingsPage() async {
    AppLog.d(_tag, '開啟設定頁');
    await Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (context) => SettingsPage(
        fields: _fields(),
        showClicks: _showClicks,
        hasOverlay: _hasOverlay,
        onShowClicks: _setShowClicks,
        showBubble: _settings.showBubble,
        hasBubble: _hasBubble,
        onShowBubble: _setShowBubble,
        backend: _backend,
        a11y: _a11y,
        onOpenA11y: widget.enableAccessibility ? _openA11y : null,
      ),
    ));
    if (mounted) setState(() {});
  }

  Future<void> _openLibraryPage() async {
    AppLog.d(_tag, '開啟腳本庫頁');
    await Navigator.of(context).push(MaterialPageRoute<void>(
      builder: (context) => LibraryPage(
        library: _library,
        defaultId: _settings.defaultScript,
        canOpen: !_running,
        onOpen: _openFromLibrary,
        onSetDefault: _setDefault,
        onDelete: _deleteFromLibrary,
        onSaveCurrent: () async {
          await _saveCurrentToLibrary();
        },
        onOpenFile: _open,
        onSaveFile: _save,
      ),
    ));
  }

  /// ⋯ on the phone bar: actions that are used less often.
  Future<void> _openMore() async {
    AppLog.d(_tag, '開啟更多選單');
    final busy = _running || _recording;
    final action = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      backgroundColor: ClickSpiritColors.card(context),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(ClickSpiritRadius.dialog)),
      ),
      builder: (context) {
        Widget item(String value, IconData icon, String label, {bool enabled = true, Color? color}) {
          final c = color ?? ClickSpiritColors.accent;
          return ListTile(
            key: Key('more-$value'),
            enabled: enabled,
            contentPadding: const EdgeInsets.symmetric(horizontal: 24),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(ClickSpiritRadius.field)),
            leading: CircleAvatar(
              backgroundColor: c.withValues(alpha: 0.14),
              child: Icon(icon, color: c),
            ),
            title: Text(label, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
            onTap: () => Navigator.of(context).pop(value),
          );
        }

        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                item(
                  'video',
                  _screenRecording ? Icons.stop_circle_rounded : Icons.videocam_rounded,
                  _screenRecording ? '停止錄影' : '錄影轉腳本',
                  enabled: _screenRecording || !busy,
                  color: ClickSpiritColors.record,
                ),
                if (widget.enableCursorCapture)
                  item('capture', Icons.my_location_rounded, '擷取座標', enabled: !_screenRecording && !busy),
                if (!widget.enableAccessibility)
                  item('emergency', Icons.front_hand_rounded, '緊急停止', color: ClickSpiritColors.danger),
                item('log', Icons.receipt_long_rounded, '事件紀錄'),
              ],
            ),
          ),
        );
      },
    );
    if (!mounted) return;
    AppLog.d(_tag, '更多選單選擇：${action ?? '取消'}');
    switch (action) {
      case 'video':
        await (_screenRecording ? _stopVideo() : _startVideo());
      case 'capture':
        await _capture();
      case 'emergency':
        await _emergency();
      case 'log':
        await showLogSheet(context, _log);
    }
  }

  /// Big glass countdown shown in the middle of the window during the start
  /// delay. It ignores pointer events except its own 停止 button.
  Widget _countdownCard(int seconds) {
    final secondary = ClickSpiritColors.secondary(context);
    return Center(
      child: GlassPanel(
        key: const Key('countdown-card'),
        radius: 28,
        padding: const EdgeInsets.fromLTRB(36, 22, 36, 22),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              '$seconds',
              key: const Key('countdown-number'),
              style: TextStyle(
                fontSize: 88,
                fontWeight: FontWeight.w700,
                height: 1.0,
                letterSpacing: -2,
                color: ClickSpiritColors.accent,
                fontFeatures: const [FontFeature.tabularFigures()],
              ),
            ),
            const SizedBox(height: 8),
            Text(
              '秒後開始此腳本',
              style: TextStyle(fontSize: 17, fontWeight: FontWeight.w600, color: ClickSpiritColors.label(context)),
            ),
            const SizedBox(height: 4),
            Text('按「停止」或緊急熱鍵可取消', style: TextStyle(fontSize: 13, color: secondary)),
            const SizedBox(height: 14),
            GlassButton(
              key: const Key('countdown-stop'),
              onPressed: _stop,
              icon: Icons.stop_rounded,
              label: '停止',
              variant: GlassButtonVariant.tinted,
            ),
          ],
        ),
      ),
    );
  }

  Widget _statusCard() {
    final secondary = ClickSpiritColors.secondary(context);
    final a11y = _a11y;
    return GlassPanel(
      padding: const EdgeInsets.fromLTRB(18, 14, 18, 14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('狀態', style: _sectionStyle(secondary)),
          if (_backend.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              '後端：$_backend',
              style: TextStyle(
                fontSize: 15,
                fontWeight: FontWeight.w600,
                letterSpacing: -0.2,
                height: 1.3,
                color: ClickSpiritColors.label(context),
              ),
            ),
          ],
          if (_backend.contains('uinput')) ...[
            const SizedBox(height: 4),
            Text(
              'Wayland（uinput）需要輸入裝置權限：使用者需加入 input 群組，或設定 udev 規則 KERNEL=="uinput", GROUP="input", MODE="0660"。',
              style: TextStyle(fontSize: 12, height: 1.35, color: secondary),
            ),
          ],
          if (widget.enableAccessibility) ...[
            const SizedBox(height: 4),
            Text(
              a11y == null
                  ? '無障礙服務：讀取中'
                  : a11y
                      ? '無障礙服務：已啟用'
                      : '無障礙服務：未啟用',
              style: TextStyle(fontSize: 12, height: 1.35, color: secondary),
            ),
          ],
        ],
      ),
    );
  }

  Widget _settingsPanel() {
    return GlassPanel(
      padding: const EdgeInsets.fromLTRB(18, 14, 18, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text('腳本設定', style: _sectionStyle(ClickSpiritColors.label(context), title: true)),
          const SizedBox(height: 12),
          Expanded(child: SingleChildScrollView(child: _settingsFields())),
        ],
      ),
    );
  }

  Widget _settingsFields() {
    return _fields(
      extra: [
        SwitchTile(
          switchKey: const Key('show-clicks-switch'),
          title: '顯示點擊位置',
          detail: showClicksDetail(_hasOverlay),
          value: _showClicks,
          onChanged: _setShowClicks,
        ),
        SwitchTile(
          switchKey: const Key('show-bubble-switch'),
          title: '顯示小浮窗',
          detail: showBubbleDetail(_hasBubble),
          value: _hasBubble && _settings.showBubble,
          onChanged: _hasBubble ? _setShowBubble : null,
        ),
        LibraryCard(
          entries: _entries,
          defaultId: _settings.defaultScript,
          canOpen: !_running,
          onSave: () => _saveCurrentToLibrary(),
          onOpen: _openFromLibrary,
          onSetDefault: _setDefault,
          onDelete: _deleteFromLibrary,
        ),
      ],
    );
  }

  Widget _mapPreview() {
    final steps = _rows.map((row) => row.step).toList();
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 6),
      child: SizedBox(
        height: MediaQuery.sizeOf(context).width >= 700 ? 168 : 120,
        child: StepMapPreview(
          markers: markersOf(steps),
          highlight: _activeStep ?? _selected,
          lastClick: _showClicks ? _lastClick : null,
        ),
      ),
    );
  }

  Widget _stepPanel() {
    return GlassPanel(
      padding: const EdgeInsets.fromLTRB(6, 12, 6, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 2, 12, 4),
            child: Row(
              children: [
                Text('步驟', style: _sectionStyle(ClickSpiritColors.label(context), title: true)),
                const SizedBox(width: 8),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                  decoration: BoxDecoration(
                    color: ClickSpiritColors.accent.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(
                    '${_rows.length}',
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      height: 1.2,
                      color: ClickSpiritColors.accent,
                    ),
                  ),
                ),
              ],
            ),
          ),
          if (_rows.isNotEmpty || _lastClick != null) _mapPreview(),
          Expanded(
            child: StepList(
              rows: _rows,
              selected: _selected,
              activeIndex: _activeStep,
              activeRepetition: _activeRepetition,
              onSelect: (index) => setState(() => _selected = index),
              onEdit: _edit,
              onDelete: _delete,
              onDuplicate: _duplicate,
              onReorder: _reorder,
              tapToEdit: !widget.enableCursorCapture,
            ),
          ),
        ],
      ),
    );
  }

  Widget _controlBar() {
    final busy = _running || _recording || _screenRecording;
    final neutral = ClickSpiritColors.isDark(context) ? const Color(0xFFE5E5EA) : const Color(0xFF1C1C1E);
    return GlassPanel(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      child: Wrap(
        spacing: 8,
        runSpacing: 8,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          GlassButton(
            onPressed: busy ? null : _start,
            icon: Icons.play_arrow_rounded,
            label: '開始',
            variant: GlassButtonVariant.filled,
          ),
          GlassButton(
            onPressed: _running ? _stop : null,
            icon: Icons.stop_rounded,
            label: '停止',
            variant: GlassButtonVariant.tinted,
            color: neutral,
          ),
          GlassButton(
            onPressed: _emergency,
            icon: Icons.front_hand_outlined,
            label: '緊急停止',
            variant: GlassButtonVariant.destructive,
          ),
          GlassButton(
            key: const Key('record-toggle'),
            onPressed: _recording ? _stopRecording : (busy ? null : _startRecording),
            icon: _recording ? Icons.stop_circle_rounded : Icons.fiber_manual_record_rounded,
            label: _recording ? '停止錄製' : '開始錄製',
            variant: GlassButtonVariant.tinted,
            color: ClickSpiritColors.record,
          ),
          GlassButton(
            key: const Key('video-record'),
            onPressed: _screenRecording ? _stopVideo : (busy ? null : _startVideo),
            icon: _screenRecording ? Icons.stop_circle_outlined : Icons.videocam_outlined,
            label: _screenRecording ? '停止錄影' : '錄影轉腳本',
            variant: GlassButtonVariant.tinted,
            color: ClickSpiritColors.record,
          ),
          if (widget.enableCursorCapture)
            GlassButton(
              onPressed: busy ? null : _capture,
              icon: Icons.my_location_outlined,
              label: '擷取座標',
              variant: GlassButtonVariant.tinted,
            ),
          if (widget.enableAccessibility)
            GlassButton(
              onPressed: _openA11y,
              icon: Icons.accessibility_new_outlined,
              label: '開啟無障礙設定',
              variant: GlassButtonVariant.tinted,
            ),
          _statusChip(),
        ],
      ),
    );
  }

  Widget _statusChip() {
    final color = _statusColor();
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 420),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: color.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(18),
          border: Border.all(color: color.withValues(alpha: 0.18)),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 7,
                height: 7,
                decoration: BoxDecoration(color: color, shape: BoxShape.circle),
              ),
              const SizedBox(width: 8),
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 360),
                child: Text(
                  _status,
                  key: const Key('status-text'),
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    height: 1.25,
                    color: color,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Color _statusColor() {
    final text = _status;
    if (isProblemStatus(text)) return ClickSpiritColors.danger;
    if (text.startsWith('錄製')) return ClickSpiritColors.danger;
    if (text.startsWith('執行')) return ClickSpiritColors.success;
    if (text.startsWith('已')) return ClickSpiritColors.accent;
    return ClickSpiritColors.systemGray;
  }

  Widget _logPane() {
    final secondary = ClickSpiritColors.secondary(context);
    final hairline =
        ClickSpiritColors.isDark(context) ? Colors.white.withValues(alpha: 0.08) : Colors.black.withValues(alpha: 0.06);
    return GlassPanel(
      padding: EdgeInsets.zero,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            onTap: () => setState(() => _logOpen = !_logOpen),
            borderRadius: BorderRadius.circular(20),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 10, 8, 10),
              child: Row(
                children: [
                  Text('事件紀錄', style: _sectionStyle(ClickSpiritColors.label(context), title: true)),
                  const Spacer(),
                  if (_log.isNotEmpty)
                    Text(
                      '${_log.length}',
                      style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: secondary),
                    ),
                  Icon(
                    _logOpen ? Icons.expand_less_rounded : Icons.expand_more_rounded,
                    color: secondary,
                    size: 22,
                  ),
                ],
              ),
            ),
          ),
          if (_logOpen) ...[
            ColoredBox(color: hairline, child: const SizedBox(height: 1)),
            SizedBox(
              height: 72,
              child: _log.isEmpty
                  ? Center(
                      child: Text('尚無事件', style: TextStyle(fontSize: 12, color: secondary)),
                    )
                  : ListView.builder(
                      controller: _logScroll,
                      padding: const EdgeInsets.symmetric(vertical: 6),
                      itemCount: _log.length,
                      itemBuilder: (context, index) {
                        final ev = _log[index];
                        return Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 1),
                          child: Text(eventLine(ev), style: kLogTextStyle.copyWith(color: secondary)),
                        );
                      },
                    ),
            ),
          ],
        ],
      ),
    );
  }

  TextStyle _sectionStyle(Color color, {bool title = false}) {
    return TextStyle(
      fontSize: title ? 17 : 12,
      fontWeight: FontWeight.w600,
      letterSpacing: title ? -0.4 : 0,
      height: 1.2,
      color: color,
    );
  }
}

/// Status lines that report a problem; shown in red and logged as warnings.
bool isProblemStatus(String text) =>
    text.contains('緊急') || text.contains('無法') || text.contains('失敗') || text.contains('錯誤') || text.contains('驗證');
