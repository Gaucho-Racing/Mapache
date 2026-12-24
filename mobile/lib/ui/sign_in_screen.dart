import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../data/gateway.dart';
import '../providers.dart';
import 'kit.dart';
import 'theme.dart';

class SignInScreen extends ConsumerStatefulWidget {
  const SignInScreen({super.key});

  @override
  ConsumerState<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends ConsumerState<SignInScreen> {
  final _email = TextEditingController();
  final _password = TextEditingController();
  final _register = TapGestureRecognizer();
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _register.onTap = () =>
        launchUrl(ref.read(configProvider).apiBaseUrl.resolve('/register'), mode: LaunchMode.externalApplication);
  }

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    _register.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_email.text.trim().isEmpty || _password.text.isEmpty) {
      setState(() => _error = 'Enter your email and password.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(sessionProvider).signIn(_email.text.trim(), _password.text);
    } on Exception catch (e) {
      if (mounted) setState(() => _error = errorMessage(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final config = ref.watch(configProvider);
    return AuthScaffold(
      child: AutofillGroup(
        child: AuthForm(
          title: 'Welcome back',
          description: 'Sign in to get back on track.',
          footer: Column(
            children: [
              Text.rich(
                TextSpan(
                  text: 'New here? ',
                  children: [
                    TextSpan(
                      text: 'Create an account',
                      recognizer: _register,
                      style: const TextStyle(color: Palette.foreground, fontWeight: FontWeight.w500),
                    ),
                  ],
                ),
                textAlign: TextAlign.center,
              ),
              if (kDebugMode) ...[
                const SizedBox(height: 16),
                Text(
                  '${config.environment} · ${config.apiBaseUrl.host}',
                  style: mono(size: 11, color: Palette.subtleForeground),
                ),
              ],
            ],
          ),
          children: [
            LabeledField(
              label: 'Email',
              child: TextField(
                controller: _email,
                enabled: !_busy,
                keyboardType: TextInputType.emailAddress,
                autocorrect: false,
                enableSuggestions: false,
                autofillHints: const [AutofillHints.email],
                textInputAction: TextInputAction.next,
                decoration: const InputDecoration(hintText: 'you@team.com'),
              ),
            ),
            const SizedBox(height: 16),
            LabeledField(
              label: 'Password',
              child: TextField(
                controller: _password,
                enabled: !_busy,
                obscureText: true,
                autofillHints: const [AutofillHints.password],
                textInputAction: TextInputAction.done,
                onSubmitted: (_) => _submit(),
              ),
            ),
            if (_error != null) ...[const SizedBox(height: 16), FormError(_error!)],
            const SizedBox(height: 16),
            Btn(
              label: _busy ? 'Signing in…' : 'Sign in',
              trailing: Icons.arrow_forward,
              variant: BtnVariant.brand,
              size: BtnSize.lg,
              expand: true,
              onPressed: _busy ? null : _submit,
            ),
          ],
        ),
      ),
    );
  }
}
