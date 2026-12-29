import 'package:flutter/material.dart';

import '../core/native.dart';
import '../core/session.dart';
import '../ui/theme.dart';

class DeviceStyleScreen extends StatelessWidget {
  const DeviceStyleScreen({super.key, required this.session});
  final Session session;

  static const tones = {'classic': 'Klasik', 'short': 'Bip singkat', 'double': 'Bip ganda'};

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Suara & tampilan')),
    body: SafeArea(
      child: ListenableBuilder(
        listenable: session,
        builder: (context, _) => ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
          children: [
            Text('Perubahan otomatis tersimpan di perangkat ini.', style: context.caption),
            const SizedBox(height: 24),
            const Text('Suara nominal', style: T.heading),
            const SizedBox(height: 10),
            Material(
              color: context.palette.surface,
              borderRadius: BorderRadius.circular(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SwitchListTile(
                    title: const Text('Ucapkan nominal', style: T.strong),
                    subtitle: Text('Setelah nada pembayaran', style: context.caption),
                    value: session.speak,
                    onChanged: session.setSpeak,
                  ),
                  if (session.speak) ...[
                    const Divider(),
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          const Text('Gaya bicara', style: T.strong),
                          const SizedBox(height: 8),
                          Wrap(
                            spacing: 8,
                            runSpacing: 4,
                            children: [
                              for (final style in const {
                                'normal': 'Normal',
                                'calm': 'Tenang',
                                'bright': 'Ceria',
                                'quick': 'Cepat',
                                'boss': 'Pak Bos',
                              }.entries)
                                ChoiceChip(
                                  label: Text(style.value),
                                  selected: session.speechStyle == style.key,
                                  onSelected: (_) => session.setSpeechStyle(style.key),
                                ),
                            ],
                          ),
                          if (session.speechStyle == 'boss')
                            Padding(
                              padding: EdgeInsets.only(top: 6),
                              child: Text('Nada lebih berat, tempo santai.', style: context.caption),
                            ),
                          if (session.voices.isNotEmpty) ...[
                            const SizedBox(height: 12),
                            const Text('Suara Indonesia di perangkat', style: T.strong),
                            const SizedBox(height: 8),
                            Wrap(
                              spacing: 8,
                              runSpacing: 4,
                              children: [
                                ChoiceChip(
                                  label: const Text('Bawaan'),
                                  selected: !session.voices.contains(session.voice),
                                  onSelected: (_) => session.setVoice(''),
                                ),
                                for (final (index, voice) in session.voices.indexed)
                                  ChoiceChip(
                                    label: Text('Suara ${index + 1}'),
                                    selected: session.voice == voice,
                                    onSelected: (_) => session.setVoice(voice),
                                  ),
                              ],
                            ),
                          ],
                          const SizedBox(height: 12),
                          OutlinedButton.icon(
                            icon: const Icon(Icons.volume_up_outlined),
                            label: const Text('Dengarkan contoh Rp25.000'),
                            onPressed: Native.previewVoice,
                          ),
                        ],
                      ),
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(height: 24),
            const Text('Nada pembayaran', style: T.heading),
            const SizedBox(height: 10),
            Material(
              color: context.palette.surface,
              borderRadius: BorderRadius.circular(18),
              clipBehavior: Clip.antiAlias,
              child: Column(
                children: [
                  for (final tone in tones.entries)
                    ListTile(
                      selected: session.chime == tone.key,
                      selectedTileColor: context.accentSoft,
                      selectedColor: context.accentDeep,
                      leading: Icon(session.chime == tone.key ? Icons.check_circle : Icons.circle_outlined),
                      title: Text(tone.value),
                      onTap: () => session.setChime(tone.key),
                      trailing: IconButton(
                        tooltip: 'Dengarkan ${tone.value}',
                        icon: const Icon(Icons.play_circle_outline_rounded),
                        onPressed: () => Native.previewChime(tone.key),
                      ),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 28),
            const Text('Tema aplikasi', style: T.heading),
            const SizedBox(height: 10),
            Column(
              spacing: 10,
              children: [
                for (final palette in Palette.values)
                  _Swatch(
                    palette: palette,
                    selected: palette == context.palette,
                    onTap: () => session.setPalette(palette.name),
                  ),
              ],
            ),
          ],
        ),
      ),
    ),
  );
}

class _Swatch extends StatelessWidget {
  const _Swatch({required this.palette, required this.selected, required this.onTap});
  final Palette palette;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    selected: selected,
    button: true,
    child: Material(
      color: palette.paper,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: selected ? context.accent : context.palette.line, width: selected ? 2 : 1),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(
            children: [
              SizedBox(
                width: 70,
                child: Column(
                  children: [
                    Container(
                      height: 28,
                      decoration: BoxDecoration(gradient: palette.gradient, borderRadius: BorderRadius.circular(6)),
                    ),
                    const SizedBox(height: 4),
                    Row(
                      spacing: 4,
                      children: [
                        for (final color in [palette.surface, palette.surface, palette.main])
                          Expanded(
                            child: Container(
                              height: 14,
                              decoration: BoxDecoration(
                                color: color,
                                borderRadius: BorderRadius.circular(4),
                                border: Border.all(color: palette.line),
                              ),
                            ),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Text(palette.label, style: T.strong.copyWith(color: palette.ink)),
              ),
              Icon(
                selected ? Icons.check_circle : Icons.circle_outlined,
                color: selected ? palette.deep : palette.faint,
              ),
            ],
          ),
        ),
      ),
    ),
  );
}
