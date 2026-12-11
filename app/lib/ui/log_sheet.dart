import 'package:flutter/material.dart';

import '../engine/click_engine.dart';
import 'theme.dart';
import '../util/app_log.dart';

/// One line of the event log, as shown in the log pane and the log sheet.
String eventLine(EngineEvent ev) => ev.message.isEmpty ? ev.kind : '${ev.kind}  ${ev.message}';

const TextStyle kLogTextStyle = TextStyle(
  fontFamily: 'Noto Sans Mono CJK TC',
  fontFamilyFallback: ['Noto Sans Mono', 'DejaVu Sans Mono', 'monospace'],
  fontSize: 12,
  height: 1.35,
);

/// Event log as a rounded bottom sheet (phones).
Future<void> showLogSheet(BuildContext context, List<EngineEvent> log) {
  AppLog.d('log', '開啟事件紀錄：${log.length} 筆');
  return showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    backgroundColor: ClickSpiritColors.card(context),
    shape: const RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(ClickSpiritRadius.dialog)),
    ),
    builder: (context) {
      final secondary = ClickSpiritColors.secondary(context);
      return SafeArea(
        child: SizedBox(
          height: MediaQuery.sizeOf(context).height * 0.5,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
                child: Text(
                  '事件紀錄',
                  style: TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w700,
                    color: ClickSpiritColors.label(context),
                  ),
                ),
              ),
              Expanded(
                child: log.isEmpty
                    ? Center(child: Text('尚無事件', style: TextStyle(fontSize: 14, color: secondary)))
                    : ListView.builder(
                        reverse: true,
                        padding: const EdgeInsets.fromLTRB(24, 4, 24, 16),
                        itemCount: log.length,
                        itemBuilder: (context, index) {
                          final ev = log[log.length - 1 - index];
                          return Padding(
                            padding: const EdgeInsets.symmetric(vertical: 2),
                            child: Text(eventLine(ev), style: kLogTextStyle.copyWith(color: secondary)),
                          );
                        },
                      ),
              ),
            ],
          ),
        ),
      );
    },
  );
}
