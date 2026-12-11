import 'package:flutter/material.dart';

import 'glass.dart';
import 'theme.dart';
import '../util/app_log.dart';

/// Fields shared by the wide home page and the phone 設定 page. The
/// controllers belong to the home page, so edits here are live there.
class ScriptSettingsFields extends StatelessWidget {
  const ScriptSettingsFields({
    super.key,
    required this.name,
    required this.repeat,
    required this.defaultInterval,
    required this.loopInterval,
    required this.startDelay,
    required this.hotkey,
    required this.showHotkey,
    this.extra = const [],
  });

  final TextEditingController name;
  final TextEditingController repeat;
  final TextEditingController defaultInterval;
  final TextEditingController loopInterval;
  final TextEditingController startDelay;
  final TextEditingController hotkey;

  /// The emergency hotkey only exists on desktops.
  final bool showHotkey;

  /// Full-width widgets after the fields (switches, 腳本庫).
  final List<Widget> extra;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final max = constraints.maxWidth;
        final columns = max >= 460 ? 2 : 1;
        const gap = 12.0;
        final width = columns == 1 ? max : (max - gap) / 2;
        Widget box(Widget child, {bool full = false}) {
          return SizedBox(width: full || columns == 1 ? max : width, child: child);
        }

        return Wrap(
          spacing: gap,
          runSpacing: gap,
          children: [
            box(GlassTextField(controller: name, label: '腳本名稱'), full: true),
            box(GlassTextField(
              fieldKey: const Key('repeat'),
              controller: repeat,
              label: '重複次數（0 代表無限）',
              keyboardType: TextInputType.number,
            )),
            box(GlassTextField(
              fieldKey: const Key('default-interval'),
              controller: defaultInterval,
              label: '預設間隔（毫秒）',
              keyboardType: TextInputType.number,
            )),
            box(GlassTextField(
              fieldKey: const Key('loop-interval'),
              controller: loopInterval,
              label: '迴圈間隔（毫秒）',
              keyboardType: TextInputType.number,
            )),
            box(GlassTextField(
              fieldKey: const Key('start-delay'),
              controller: startDelay,
              label: '幾秒後開始此腳本（0 = 立即）',
              keyboardType: TextInputType.number,
            )),
            if (showHotkey) box(GlassTextField(controller: hotkey, label: '緊急停止熱鍵')),
            for (final w in extra) box(w, full: true),
          ],
        );
      },
    );
  }
}

/// A title, a line of explanation and a switch.
class SwitchTile extends StatelessWidget {
  const SwitchTile({
    super.key,
    required this.switchKey,
    required this.title,
    required this.detail,
    required this.value,
    required this.onChanged,
  });

  final Key switchKey;
  final String title;
  final String detail;
  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontSize: 15,
                  fontWeight: FontWeight.w600,
                  height: 1.3,
                  color: ClickSpiritColors.label(context),
                ),
              ),
              const SizedBox(height: 2),
              Text(detail, style: TextStyle(fontSize: 12, height: 1.35, color: ClickSpiritColors.secondary(context))),
            ],
          ),
        ),
        const SizedBox(width: 8),
        Switch(key: switchKey, value: value, onChanged: onChanged),
      ],
    );
  }
}

String showClicksDetail(bool hasOverlay) =>
    hasOverlay ? '執行時在每次點擊處顯示漣漪與步驟編號。浮層在所有視窗上方，不會擋住滑鼠或觸控。' : '此平台目前沒有系統浮層，點擊位置只顯示在本視窗的預覽中。';

String showBubbleDetail(bool hasBubble) => hasBubble
    ? '常駐在所有視窗上方、可拖曳的小圓點；點一下展開：開始錄製（再點停止並存成新腳本）、開始腳本（執行預設腳本）、停止腳本。腳本不會點到它，錄製也不會記錄它。'
    : '此平台目前沒有小浮窗（Linux X11 與 Android 才有）。';

/// Phone 設定 page: script fields, switches and the accessibility service.
class SettingsPage extends StatefulWidget {
  const SettingsPage({
    super.key,
    required this.fields,
    required this.showClicks,
    required this.hasOverlay,
    required this.onShowClicks,
    required this.showBubble,
    required this.hasBubble,
    required this.onShowBubble,
    required this.backend,
    this.a11y,
    this.onOpenA11y,
  });

  /// Built by the home page so it shares its controllers.
  final ScriptSettingsFields fields;
  final bool showClicks;
  final bool hasOverlay;
  final Future<void> Function(bool) onShowClicks;
  final bool showBubble;
  final bool hasBubble;
  final Future<void> Function(bool) onShowBubble;
  final String backend;

  /// Android accessibility service; null hides the row.
  final bool? a11y;
  final Future<void> Function()? onOpenA11y;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  late bool _showClicks = widget.showClicks;
  late bool _showBubble = widget.showBubble;

  @override
  void initState() {
    super.initState();
    AppLog.d('settings', '設定頁：點擊位置 $_showClicks、小浮窗 $_showBubble、無障礙 ${widget.a11y}');
  }

  @override
  Widget build(BuildContext context) {
    final secondary = ClickSpiritColors.secondary(context);
    return GlassBackground(
      child: Scaffold(
        backgroundColor: Colors.transparent,
        appBar: AppBar(
          forceMaterialTransparency: true,
          title: const Text('設定'),
        ),
        body: ListView(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 32),
          children: [
            _section(context, '腳本', widget.fields),
            const SizedBox(height: 14),
            _section(
              context,
              '顯示',
              Column(
                children: [
                  SwitchTile(
                    switchKey: const Key('show-clicks-switch'),
                    title: '顯示點擊位置',
                    detail: showClicksDetail(widget.hasOverlay),
                    value: _showClicks,
                    onChanged: (on) async {
                      AppLog.i('settings', '顯示點擊位置 → $on');
                      setState(() => _showClicks = on);
                      await widget.onShowClicks(on);
                    },
                  ),
                  const SizedBox(height: 14),
                  SwitchTile(
                    switchKey: const Key('show-bubble-switch'),
                    title: '顯示小浮窗',
                    detail: showBubbleDetail(widget.hasBubble),
                    value: widget.hasBubble && _showBubble,
                    onChanged: widget.hasBubble
                        ? (on) async {
                            AppLog.i('settings', '顯示小浮窗 → $on');
                            setState(() => _showBubble = on);
                            await widget.onShowBubble(on);
                          }
                        : null,
                  ),
                ],
              ),
            ),
            if (widget.onOpenA11y != null) ...[
              const SizedBox(height: 14),
              _section(
                context,
                '無障礙服務',
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        widget.a11y == true ? '已啟用，點擊精靈可以點擊與截圖。' : '未啟用。點擊精靈需要它才能點擊與截圖。',
                        style: TextStyle(fontSize: 14, height: 1.35, color: ClickSpiritColors.label(context)),
                      ),
                    ),
                    const SizedBox(width: 8),
                    GlassButton(
                      onPressed: widget.onOpenA11y,
                      icon: Icons.accessibility_new_rounded,
                      label: '開啟設定',
                      variant: GlassButtonVariant.tinted,
                    ),
                  ],
                ),
              ),
            ],
            if (widget.backend.isNotEmpty) ...[
              const SizedBox(height: 18),
              Text(
                '後端：${widget.backend}',
                textAlign: TextAlign.center,
                style: TextStyle(fontSize: 12, color: secondary),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _section(BuildContext context, String title, Widget child) {
    return GlassPanel(
      padding: const EdgeInsets.fromLTRB(18, 14, 18, 18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            title,
            style: TextStyle(
              fontSize: 13,
              fontWeight: FontWeight.w600,
              color: ClickSpiritColors.secondary(context),
            ),
          ),
          const SizedBox(height: 12),
          child,
        ],
      ),
    );
  }
}
