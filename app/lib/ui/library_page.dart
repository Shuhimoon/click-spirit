import 'package:flutter/material.dart';

import '../model/script_library.dart';
import 'glass.dart';
import 'theme.dart';
import '../util/app_log.dart';

/// 腳本庫 list: saved scripts with 開啟 / 設為預設 / 刪除. Used inline on wide
/// layouts and inside [LibraryPage] on phones.
class LibraryCard extends StatelessWidget {
  const LibraryCard({
    super.key,
    required this.entries,
    required this.defaultId,
    required this.canOpen,
    required this.onSave,
    required this.onOpen,
    required this.onSetDefault,
    required this.onDelete,
  });

  final List<LibraryEntry> entries;
  final String defaultId;

  /// Off while a script runs.
  final bool canOpen;
  final VoidCallback onSave;
  final ValueChanged<LibraryEntry> onOpen;
  final ValueChanged<LibraryEntry> onSetDefault;
  final ValueChanged<LibraryEntry> onDelete;

  @override
  Widget build(BuildContext context) {
    final secondary = ClickSpiritColors.secondary(context);
    final label = ClickSpiritColors.label(context);
    return Container(
      key: const Key('library-card'),
      padding: const EdgeInsets.fromLTRB(14, 10, 8, 10),
      decoration: BoxDecoration(
        color: ClickSpiritColors.accent.withValues(alpha: 0.06),
        borderRadius: BorderRadius.circular(ClickSpiritRadius.field),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text('腳本庫', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600, color: label)),
              ),
              TextButton.icon(
                key: const Key('library-save'),
                onPressed: onSave,
                style: TextButton.styleFrom(shape: const StadiumBorder()),
                icon: const Icon(Icons.library_add_rounded, size: 18),
                label: const Text('存入目前腳本'),
              ),
            ],
          ),
          if (entries.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 6),
              child: Text('還沒有腳本。錄製的腳本會自動存進來。', style: TextStyle(fontSize: 12, color: secondary)),
            ),
          for (final e in entries) _row(context, e),
        ],
      ),
    );
  }

  Widget _row(BuildContext context, LibraryEntry e) {
    final isDefault = e.id == defaultId;
    final secondary = ClickSpiritColors.secondary(context);
    return Padding(
      key: Key('library-row-${e.name}'),
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        children: [
          Icon(
            isDefault ? Icons.star_rounded : Icons.description_rounded,
            size: 18,
            color: isDefault ? ClickSpiritColors.warning : secondary,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  e.name,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600, color: ClickSpiritColors.label(context)),
                ),
                Text(isDefault ? '${e.steps} 步 · 預設' : '${e.steps} 步',
                    style: TextStyle(fontSize: 11, color: secondary)),
              ],
            ),
          ),
          IconButton(
            key: Key('library-open-${e.name}'),
            tooltip: '開啟',
            visualDensity: VisualDensity.compact,
            onPressed: canOpen ? () => onOpen(e) : null,
            icon: const Icon(Icons.edit_note_rounded, size: 20),
          ),
          IconButton(
            key: Key('library-default-${e.name}'),
            tooltip: isDefault ? '已是預設' : '設為預設',
            visualDensity: VisualDensity.compact,
            onPressed: isDefault ? null : () => onSetDefault(e),
            icon: Icon(isDefault ? Icons.star_rounded : Icons.star_outline_rounded, size: 20),
          ),
          IconButton(
            key: Key('library-delete-${e.name}'),
            tooltip: '刪除',
            visualDensity: VisualDensity.compact,
            onPressed: () => onDelete(e),
            icon: const Icon(Icons.delete_outline_rounded, size: 20, color: ClickSpiritColors.danger),
          ),
        ],
      ),
    );
  }
}

/// Phone 腳本庫 page. It reloads the list itself after each action; opening a
/// script goes back to the home page.
class LibraryPage extends StatefulWidget {
  const LibraryPage({
    super.key,
    required this.library,
    required this.defaultId,
    required this.canOpen,
    required this.onOpen,
    required this.onSetDefault,
    required this.onDelete,
    required this.onSaveCurrent,
    required this.onOpenFile,
    required this.onSaveFile,
  });

  final ScriptLibrary library;
  final String defaultId;
  final bool canOpen;
  final Future<void> Function(LibraryEntry) onOpen;
  final Future<void> Function(LibraryEntry) onSetDefault;
  final Future<void> Function(LibraryEntry) onDelete;
  final Future<void> Function() onSaveCurrent;
  final Future<void> Function() onOpenFile;
  final Future<void> Function() onSaveFile;

  @override
  State<LibraryPage> createState() => _LibraryPageState();
}

class _LibraryPageState extends State<LibraryPage> {
  List<LibraryEntry> _entries = const [];
  late String _defaultId = widget.defaultId;

  @override
  void initState() {
    super.initState();
    _reload();
  }

  Future<void> _reload() async {
    try {
      final list = await widget.library.list();
      AppLog.d(_tag, '腳本庫有 ${list.length} 個腳本');
      if (mounted) setState(() => _entries = list);
    } catch (e, st) {
      AppLog.e(_tag, '讀取腳本庫失敗', e, st);
    }
  }

  static const _tag = 'library';

  Future<void> _openAndClose(Future<void> Function() open) async {
    AppLog.i(_tag, '開啟腳本後回到首頁');
    await open();
    if (mounted) Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    return GlassBackground(
      child: Scaffold(
        backgroundColor: Colors.transparent,
        appBar: AppBar(forceMaterialTransparency: true, title: const Text('腳本庫')),
        body: ListView(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 32),
          children: [
            LibraryCard(
              entries: _entries,
              defaultId: _defaultId,
              canOpen: widget.canOpen,
              onSave: () async {
                AppLog.i(_tag, '存入目前腳本');
                await widget.onSaveCurrent();
                await _reload();
              },
              onOpen: (e) => _openAndClose(() => widget.onOpen(e)),
              onSetDefault: (e) async {
                AppLog.i(_tag, '設為預設：${e.id}');
                await widget.onSetDefault(e);
                if (mounted) setState(() => _defaultId = e.id);
              },
              onDelete: (e) async {
                AppLog.i(_tag, '刪除：${e.id}');
                await widget.onDelete(e);
                if (mounted && _defaultId == e.id) setState(() => _defaultId = '');
                await _reload();
              },
            ),
            const SizedBox(height: 16),
            Row(
              children: [
                Expanded(
                  child: GlassButton(
                    onPressed: widget.canOpen ? () => _openAndClose(widget.onOpenFile) : null,
                    icon: Icons.folder_open_rounded,
                    label: '從檔案開啟',
                    variant: GlassButtonVariant.tinted,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: GlassButton(
                    onPressed: widget.onSaveFile,
                    icon: Icons.save_alt_rounded,
                    label: '儲存成檔案',
                    variant: GlassButtonVariant.tinted,
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
