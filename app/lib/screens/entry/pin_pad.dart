import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../ui/theme.dart';
import '../../ui/widgets.dart';

/// PIN dots and a keypad without "000". Calls [onDone] when [length]
/// digits are entered; for create mode, [length] is null and a button
/// confirms 4 to 6 digits.
class PinPad extends StatefulWidget {
  const PinPad({super.key, required this.onDone, this.length, this.error, this.busy = false, this.button});
  final Future<void> Function(String pin) onDone;
  final int? length;
  final String? error;
  final bool busy;
  final String? button;
  @override
  State<PinPad> createState() => PinPadState();
}

class PinPadState extends State<PinPad> {
  String pin = '';

  void clear() => setState(() => pin = '');

  void key(String k) {
    if (widget.busy) return;
    setState(() {
      if (k == '<') {
        if (pin.isNotEmpty) pin = pin.substring(0, pin.length - 1);
      } else if (pin.length < 6) {
        pin += k;
      }
    });
    if (widget.length != null && pin.length == widget.length) widget.onDone(pin);
  }

  @override
  void didUpdateWidget(PinPad oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.error != null && widget.error != oldWidget.error) {
      HapticFeedback.heavyImpact();
      pin = '';
    }
  }

  @override
  Widget build(BuildContext context) {
    final slots = widget.length ?? (pin.length < 4 ? 4 : pin.length);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            for (var i = 0; i < slots; i++)
              Container(
                width: 16,
                height: 16,
                margin: const EdgeInsets.symmetric(horizontal: 8),
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: i < pin.length ? context.palette.ink : Colors.transparent,
                  border: Border.all(color: i < pin.length ? context.palette.ink : context.palette.faint, width: 2),
                ),
              ),
          ],
        ),
        SizedBox(
          height: 44,
          child: Center(
            child: widget.busy
                ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2.5))
                : Text(widget.error ?? '', style: TextStyle(color: context.palette.problem, fontWeight: FontWeight.w600)),
          ),
        ),
        Keypad(thousands: false, keyHeight: 64, onKey: key),
        if (widget.length == null) ...[
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: PrimaryButton(
              label: widget.button ?? 'Simpan PIN',
              busy: widget.busy,
              onPressed: pin.length >= 4 ? () => widget.onDone(pin) : null,
            ),
          ),
        ],
      ],
    );
  }
}
