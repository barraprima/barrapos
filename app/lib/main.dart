import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'core/native.dart';
import 'core/session.dart';
import 'screens/home_shell.dart';
import 'screens/open_shift_screen.dart';
import 'screens/pair_screen.dart';
import 'screens/staff_screen.dart';
import 'ui/theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  final session = Session();
  session.init();
  runApp(BarraApp(session: session));
}

class BarraApp extends StatelessWidget {
  const BarraApp({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'BarraPOS',
    debugShowCheckedModeBanner: false,
    theme: appTheme(),
    // Back on a top-level screen sends the app to the background: the
    // soundbox keeps running and the app opens where it was.
    home: PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) Native.open('background');
      },
      child: ListenableBuilder(
        listenable: session,
        builder: (context, _) => switch (session.stage) {
          Stage.loading => const Scaffold(body: Center(child: CircularProgressIndicator())),
          Stage.unpaired => PairScreen(session: session),
          Stage.signedOut => StaffScreen(key: ValueKey(session.me['device_id']), session: session),
          Stage.noShift => OpenShiftScreen(session: session),
          Stage.ready => HomeShell(session: session),
        },
      ),
    ),
  );
}
