import 'dart:developer' as developer;

import 'package:flutter/foundation.dart';

enum LogLevel { debug, info, warning, error }

/// One log line, kept in [AppLog.recent].
class LogRecord {
  const LogRecord(this.level, this.tag, this.message, this.time, {this.error});

  final LogLevel level;
  final String tag;
  final String message;
  final DateTime time;
  final Object? error;

  @override
  String toString() {
    final head = '${level.name.toUpperCase()} [$tag] $message';
    return error == null ? head : '$head ($error)';
  }
}

/// App log with a debug level and a normal level.
///
/// Debug lines ([d]) are only written when [debugEnabled] is on, which it is
/// in debug builds. Info, warning and error lines are always written. Lines go
/// to `dart:developer` (logcat on Android, the console on desktops) and the
/// newest [maxRecent] are kept in memory.
class AppLog {
  AppLog._();

  static bool debugEnabled = kDebugMode;
  static const int maxRecent = 500;
  static final List<LogRecord> _recent = [];

  /// Extra receiver for every written line (tests).
  static void Function(LogRecord record)? sink;

  static List<LogRecord> get recent => List.unmodifiable(_recent);

  static void clear() => _recent.clear();

  static void d(String tag, String message) => _write(LogLevel.debug, tag, message);

  static void i(String tag, String message) => _write(LogLevel.info, tag, message);

  static void w(String tag, String message, [Object? error]) => _write(LogLevel.warning, tag, message, error);

  static void e(String tag, String message, [Object? error, StackTrace? stack]) =>
      _write(LogLevel.error, tag, message, error, stack);

  static int _developerLevel(LogLevel level) => switch (level) {
        LogLevel.debug => 500,
        LogLevel.info => 800,
        LogLevel.warning => 900,
        LogLevel.error => 1000,
      };

  static void _write(LogLevel level, String tag, String message, [Object? error, StackTrace? stack]) {
    if (level == LogLevel.debug && !debugEnabled) return;
    final record = LogRecord(level, tag, message, DateTime.now(), error: error);
    _recent.add(record);
    if (_recent.length > maxRecent) _recent.removeRange(0, _recent.length - maxRecent);
    developer.log(
      message,
      name: 'click_spirit.$tag',
      level: _developerLevel(level),
      error: error,
      stackTrace: stack,
    );
    sink?.call(record);
  }
}
