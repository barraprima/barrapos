import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'core/native.dart';
import 'core/session.dart';
import 'screens/entry/create_pin_screen.dart';
import 'screens/entry/welcome_screen.dart';
import 'screens/entry/who_screen.dart';
import 'screens/home_shell.dart';
import 'screens/kitchen_screen.dart';
import 'screens/open_shift_screen.dart';
import 'ui/theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // Phones stay portrait; tablets (shortest side >= 600 dp) may turn.
  final view = WidgetsBinding.instance.platformDispatcher.views.first;
  final shortest = view.physicalSize.shortestSide / view.devicePixelRatio;
  if (shortest < 600) SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  final session = Session();
  session.init();
  runApp(BarraApp(session: session));
}

class BarraApp extends StatelessWidget {
  const BarraApp({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder<String>(
    valueListenable: session.palette,
    builder: (context, palette, home) =>
        MaterialApp(title: 'BarraPOS', debugShowCheckedModeBanner: false, theme: appTheme(palette), home: home),
    // Back on a top-level screen sends the app to the background: the
    // soundbox keeps running and the app opens where it was.
    child: PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) Native.open('background');
      },
      child: ListenableBuilder(
        listenable: session,
        builder: (context, _) => switch (session.stage) {
          Stage.kitchen => KitchenScreen(session: session),
          Stage.loading => const Scaffold(body: Center(child: CircularProgressIndicator())),
          Stage.unpaired => WelcomeScreen(session: session),
          Stage.signedOut => WhoScreen(session: session),
          Stage.needPin => CreatePinScreen(session: session),
          Stage.noShift => OpenShiftScreen(session: session),
          Stage.ready => HomeShell(session: session),
        },
      ),
    ),
  );
}
