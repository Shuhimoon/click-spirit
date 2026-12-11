import 'dart:convert';
import 'dart:io';

import 'package:path_provider/path_provider.dart';

import '../util/app_log.dart';

const _tag = 'Settings';

/// User preferences that outlive a session.
class AppSettings {
  const AppSettings({this.showClicks = true, this.showBubble = false, this.defaultScript = ''});

  /// 顯示點擊位置: draw the run-time click overlay. On by default.
  final bool showClicks;

  /// 顯示小浮窗: the always-on-top floating bubble. Off by default.
  final bool showBubble;

  /// Library id of the script the bubble's 開始腳本 runs. Empty means none.
  final String defaultScript;

  AppSettings copyWith({bool? showClicks, bool? showBubble, String? defaultScript}) => AppSettings(
        showClicks: showClicks ?? this.showClicks,
        showBubble: showBubble ?? this.showBubble,
        defaultScript: defaultScript ?? this.defaultScript,
      );

  Map<String, Object?> toJson() => {
        'show_clicks': showClicks,
        'show_bubble': showBubble,
        'default_script': defaultScript,
      };

  factory AppSettings.fromJson(Map<String, dynamic> json) {
    final show = json['show_clicks'];
    final bubble = json['show_bubble'];
    final def = json['default_script'];
    return AppSettings(
      showClicks: show is bool ? show : true,
      showBubble: bubble is bool ? bubble : false,
      defaultScript: def is String ? def : '',
    );
  }
}

/// Loads and saves [AppSettings]. Failures fall back to defaults.
abstract class SettingsStore {
  Future<AppSettings> load();
  Future<void> save(AppSettings settings);
}

/// Keeps settings in memory. Used by tests.
class MemorySettingsStore implements SettingsStore {
  MemorySettingsStore([this.value = const AppSettings()]);

  AppSettings value;
  int saves = 0;

  @override
  Future<AppSettings> load() async => value;

  @override
  Future<void> save(AppSettings settings) async {
    value = settings;
    saves++;
  }
}

/// Stores settings as `settings.json` in the app support directory.
class FileSettingsStore implements SettingsStore {
  FileSettingsStore({this.directory});

  /// Overrides the folder. Null uses path_provider's support directory.
  final Directory? directory;

  Future<File> _file() async {
    final dir = directory ?? await getApplicationSupportDirectory();
    return File('${dir.path}${Platform.pathSeparator}settings.json');
  }

  @override
  Future<AppSettings> load() async {
    File? file;
    try {
      file = await _file();
      if (!await file.exists()) {
        AppLog.d(_tag, '沒有設定檔 ${file.path}，用預設值');
        return const AppSettings();
      }
      final decoded = jsonDecode(await file.readAsString());
      if (decoded is Map) {
        AppLog.d(_tag, '已讀取 ${file.path}');
        return AppSettings.fromJson(Map<String, dynamic>.from(decoded));
      }
      AppLog.w(_tag, '設定檔格式不對，改用預設值：${file.path}');
    } catch (e) {
      AppLog.w(_tag, '設定檔讀不到或壞掉，改用預設值：${file?.path ?? '(未知路徑)'}', e);
    }
    return const AppSettings();
  }

  @override
  Future<void> save(AppSettings settings) async {
    final file = await _file();
    try {
      await file.parent.create(recursive: true);
      await file.writeAsString(jsonEncode(settings.toJson()));
      AppLog.d(_tag, '已儲存 ${file.path}');
    } catch (e, st) {
      AppLog.e(_tag, '設定存不進 ${file.path}', e, st);
      rethrow;
    }
  }
}
