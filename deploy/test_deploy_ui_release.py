import sqlite3
import tempfile
import unittest
from pathlib import Path
from unittest.mock import call, patch

import deploy_ui_release as deployment


class IncrementalDeploymentTest(unittest.TestCase):
    def test_arguments_reject_traversal_and_accept_versioned_artifacts(self):
        checksum = 'a' * 64
        deployment.validate_arguments('release-122', 'tn-assistant-preview122.apk', (checksum,) * 3)
        for args in (
            ('../release', 'tn-assistant-preview122.apk', (checksum,) * 3),
            ('release', '../tn-assistant-preview122.apk', (checksum,) * 3),
            ('release', 'tn-assistant-preview122.apk', ('A' * 64,) * 3),
        ):
            with self.subTest(args=args), self.assertRaises(RuntimeError):
                deployment.validate_arguments(*args)

    def test_readiness_gate_rejects_liveness_and_stale_provider_checks(self):
        self.assertTrue(deployment.readiness_passes(200, {'ready': True, 'status': 'ready'}))
        self.assertFalse(deployment.readiness_passes(200, {'status': 'ok'}))
        self.assertFalse(deployment.readiness_passes(200, {'ready': False, 'status': 'not_ready'}))
        self.assertFalse(deployment.readiness_passes(503, {'ready': True, 'status': 'ready'}))

    def test_database_state_accepts_version_one_shape(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'database.sqlite'
            connection = sqlite3.connect(path)
            connection.executescript('''
                CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
                INSERT INTO schema_migrations VALUES (1, 'fixture');
                CREATE TABLE users(id TEXT, username TEXT, name TEXT, role TEXT, password_hash TEXT, device_limit INTEGER, created_at TEXT);
                CREATE TABLE devices(id TEXT, user_id TEXT, name TEXT, created_at TEXT);
                CREATE TABLE sessions(id TEXT, user_id TEXT, device_id TEXT, access_hash TEXT, refresh_hash TEXT, family TEXT, access_expires INTEGER, refresh_expires INTEGER, revoked INTEGER);
                CREATE TABLE settings(user_id TEXT, data TEXT);
                CREATE TABLE records(kind TEXT, id TEXT, owner TEXT, data TEXT, created_at TEXT);
                INSERT INTO records VALUES ('config', 'runtime', '', '{"runtime_mode":"independent"}', 'fixture');
                CREATE TABLE activation_codes(code TEXT, product_id TEXT, remaining INTEGER, expires_at TEXT, created_at TEXT);
                CREATE TABLE redemptions(code TEXT, user_id TEXT, entitlement_id TEXT);
                CREATE TABLE payments(id TEXT, user_id TEXT, product_id TEXT, status TEXT, amount INTEGER, currency TEXT, duration_days INTEGER, created_at TEXT);
                CREATE TABLE payment_events(event_id TEXT, order_id TEXT, status TEXT, created_at TEXT);
                CREATE TABLE entitlements(id TEXT, user_id TEXT, product_id TEXT, source TEXT, starts_at TEXT, expires_at TEXT);
                CREATE TABLE link_codes(code TEXT, user_id TEXT, device_id TEXT, status TEXT, expires_at TEXT, linked_user_id TEXT, source TEXT);
            ''')
            state = deployment.database_state(connection)
            self.assertEqual([1], state['migration_history'])
            self.assertIsNone(state['managed_road_index_consistent'])
            connection.close()

    def test_database_state_rejects_future_or_malformed_migration_history(self):
        for history in ((2,), (1, 3), (1, 2, 3)):
            with self.subTest(history=history), tempfile.TemporaryDirectory() as temporary:
                path = Path(temporary) / 'database.sqlite'
                connection = sqlite3.connect(path)
                connection.execute('CREATE TABLE schema_migrations(version INTEGER, applied_at TEXT)')
                connection.executemany('INSERT INTO schema_migrations VALUES (?, ?)', ((version, 'fixture') for version in history))
                connection.commit()
                try:
                    with self.assertRaises(RuntimeError) as failure:
                        deployment.database_state(connection)
                    self.assertIn(failure.exception.args[0], {
                        'Existing application database is incomplete',
                        'This incremental deployment requires a supported contiguous database schema',
                    })
                finally:
                    connection.close()

    def test_database_state_rejects_inconsistent_managed_road_index(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'database.sqlite'
            connection = sqlite3.connect(path)
            connection.executescript('''
                CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
                INSERT INTO schema_migrations VALUES (1, 'fixture');
                INSERT INTO schema_migrations VALUES (2, 'fixture');
                CREATE TABLE users(id TEXT, username TEXT, name TEXT, role TEXT, password_hash TEXT, device_limit INTEGER, created_at TEXT);
                CREATE TABLE devices(id TEXT, user_id TEXT, name TEXT, created_at TEXT);
                CREATE TABLE sessions(id TEXT, user_id TEXT, device_id TEXT, access_hash TEXT, refresh_hash TEXT, family TEXT, access_expires INTEGER, refresh_expires INTEGER, revoked INTEGER);
                CREATE TABLE settings(user_id TEXT, data TEXT);
                CREATE TABLE records(kind TEXT, id TEXT, owner TEXT, data TEXT, created_at TEXT);
                INSERT INTO records VALUES ('config', 'runtime', '', '{"runtime_mode":"independent"}', 'fixture');
                CREATE TABLE activation_codes(code TEXT, product_id TEXT, remaining INTEGER, expires_at TEXT, created_at TEXT);
                CREATE TABLE redemptions(code TEXT, user_id TEXT, entitlement_id TEXT);
                CREATE TABLE payments(id TEXT, user_id TEXT, product_id TEXT, status TEXT, amount INTEGER, currency TEXT, duration_days INTEGER, created_at TEXT);
                CREATE TABLE payment_events(event_id TEXT, order_id TEXT, status TEXT, created_at TEXT);
                CREATE TABLE entitlements(id TEXT, user_id TEXT, product_id TEXT, source TEXT, starts_at TEXT, expires_at TEXT);
                CREATE TABLE link_codes(code TEXT, user_id TEXT, device_id TEXT, status TEXT, expires_at TEXT, linked_user_id TEXT, source TEXT);
                CREATE TABLE speech_provider_checks(kind TEXT, provider TEXT, last_success_utc TEXT);
                CREATE TABLE deepgram_usage(month_utc TEXT, audio_ms INTEGER);
                CREATE TABLE azure_tts_usage(month_utc TEXT, chars INTEGER);
                CREATE TABLE managed_roads(id TEXT, kind TEXT, latitude REAL, longitude REAL, data TEXT);
                CREATE VIRTUAL TABLE managed_road_index USING rtree(id,min_lat,max_lat,min_lon,max_lon);
                INSERT INTO managed_roads VALUES ('road-1', 'road', 10.0, 106.0, '{}');
                INSERT INTO managed_road_index VALUES (1, 10.1, 10.1, 106.0, 106.0);
            ''')
            with self.assertRaisesRegex(RuntimeError, 'spatial index'):
                deployment.database_state(connection)
            connection.close()

    def test_database_state_rejects_ordinary_managed_road_index_table(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'database.sqlite'
            connection = sqlite3.connect(path)
            connection.executescript('''
                CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
                INSERT INTO schema_migrations VALUES (1, 'fixture');
                INSERT INTO schema_migrations VALUES (2, 'fixture');
                CREATE TABLE users(id TEXT, username TEXT, name TEXT, role TEXT, password_hash TEXT, device_limit INTEGER, created_at TEXT);
                CREATE TABLE devices(id TEXT, user_id TEXT, name TEXT, created_at TEXT);
                CREATE TABLE sessions(id TEXT, user_id TEXT, device_id TEXT, access_hash TEXT, refresh_hash TEXT, family TEXT, access_expires INTEGER, refresh_expires INTEGER, revoked INTEGER);
                CREATE TABLE settings(user_id TEXT, data TEXT);
                CREATE TABLE records(kind TEXT, id TEXT, owner TEXT, data TEXT, created_at TEXT);
                INSERT INTO records VALUES ('config', 'runtime', '', '{"runtime_mode":"independent"}', 'fixture');
                CREATE TABLE activation_codes(code TEXT, product_id TEXT, remaining INTEGER, expires_at TEXT, created_at TEXT);
                CREATE TABLE redemptions(code TEXT, user_id TEXT, entitlement_id TEXT);
                CREATE TABLE payments(id TEXT, user_id TEXT, product_id TEXT, status TEXT, amount INTEGER, currency TEXT, duration_days INTEGER, created_at TEXT);
                CREATE TABLE payment_events(event_id TEXT, order_id TEXT, status TEXT, created_at TEXT);
                CREATE TABLE entitlements(id TEXT, user_id TEXT, product_id TEXT, source TEXT, starts_at TEXT, expires_at TEXT);
                CREATE TABLE link_codes(code TEXT, user_id TEXT, device_id TEXT, status TEXT, expires_at TEXT, linked_user_id TEXT, source TEXT);
                CREATE TABLE speech_provider_checks(kind TEXT, provider TEXT, last_success_utc TEXT);
                CREATE TABLE deepgram_usage(month_utc TEXT, audio_ms INTEGER);
                CREATE TABLE azure_tts_usage(month_utc TEXT, chars INTEGER);
                CREATE TABLE managed_roads(id TEXT, kind TEXT, latitude REAL, longitude REAL, data TEXT);
                CREATE TABLE managed_road_index(id INTEGER, min_lat REAL, max_lat REAL, min_lon REAL, max_lon REAL);
            ''')
            try:
                with self.assertRaisesRegex(RuntimeError, 'spatial index'):
                    deployment.database_state(connection)
            finally:
                connection.close()

    def test_database_state_accepts_rtree_float_rounding(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'database.sqlite'
            connection = sqlite3.connect(path)
            connection.executescript('''
                CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
                INSERT INTO schema_migrations VALUES (1, 'fixture');
                INSERT INTO schema_migrations VALUES (2, 'fixture');
                CREATE TABLE users(id TEXT, username TEXT, name TEXT, role TEXT, password_hash TEXT, device_limit INTEGER, created_at TEXT);
                CREATE TABLE devices(id TEXT, user_id TEXT, name TEXT, created_at TEXT);
                CREATE TABLE sessions(id TEXT, user_id TEXT, device_id TEXT, access_hash TEXT, refresh_hash TEXT, family TEXT, access_expires INTEGER, refresh_expires INTEGER, revoked INTEGER);
                CREATE TABLE settings(user_id TEXT, data TEXT);
                CREATE TABLE records(kind TEXT, id TEXT, owner TEXT, data TEXT, created_at TEXT);
                INSERT INTO records VALUES ('config', 'runtime', '', '{"runtime_mode":"independent"}', 'fixture');
                CREATE TABLE activation_codes(code TEXT, product_id TEXT, remaining INTEGER, expires_at TEXT, created_at TEXT);
                CREATE TABLE redemptions(code TEXT, user_id TEXT, entitlement_id TEXT);
                CREATE TABLE payments(id TEXT, user_id TEXT, product_id TEXT, status TEXT, amount INTEGER, currency TEXT, duration_days INTEGER, created_at TEXT);
                CREATE TABLE payment_events(event_id TEXT, order_id TEXT, status TEXT, created_at TEXT);
                CREATE TABLE entitlements(id TEXT, user_id TEXT, product_id TEXT, source TEXT, starts_at TEXT, expires_at TEXT);
                CREATE TABLE link_codes(code TEXT, user_id TEXT, device_id TEXT, status TEXT, expires_at TEXT, linked_user_id TEXT, source TEXT);
                CREATE TABLE speech_provider_checks(kind TEXT, provider TEXT, last_success_utc TEXT);
                CREATE TABLE deepgram_usage(month_utc TEXT, audio_ms INTEGER);
                CREATE TABLE azure_tts_usage(month_utc TEXT, chars INTEGER);
                CREATE TABLE managed_roads(id TEXT, kind TEXT, latitude REAL, longitude REAL, data TEXT);
                CREATE VIRTUAL TABLE managed_road_index USING rtree(id,min_lat,max_lat,min_lon,max_lon);
                INSERT INTO managed_roads VALUES ('road-1', 'road', 10.1, 106.2, '{}');
                INSERT INTO managed_road_index SELECT rowid,latitude,latitude,longitude,longitude FROM managed_roads;
            ''')
            try:
                state = deployment.database_state(connection)
                self.assertTrue(state['managed_road_index_consistent'])
            finally:
                connection.close()

    def test_database_state_compatible_allows_only_unchanged_or_planned_upgrade(self):
        unchanged = {'migration_history': [1], 'counts': {'users': 1},
                     'table_sha256': {'users': 'same'}, 'schema': [('table', 'users', 'users', 'sql')]}
        self.assertEqual(
            {'applied': False, 'from': [1], 'to': [1]},
            deployment.database_state_compatible(unchanged, dict(unchanged)),
        )
        migrated_before = {
            'migration_history': [1],
            'counts': {'users': 1, 'records': 1},
            'table_sha256': {'users': 'u', 'records': 'r'},
            'schema': [
                ('table', 'users', 'users', 'users-sql'),
                ('table', 'records', 'records', 'records-sql'),
            ],
        }
        migrated_after = {
            'migration_history': [1, 2],
            'counts': {'users': 1, 'records': 1, 'managed_road_index': 0},
            'table_sha256': {
                'users': 'u', 'records': 'r', 'managed_road_index': 'index',
            },
            'schema': migrated_before['schema'] + [
                ('table', 'managed_road_index', 'managed_road_index', 'index-sql'),
            ],
            'managed_road_index_consistent': True,
        }
        self.assertEqual(
            {'applied': True, 'from': [1], 'to': [1, 2]},
            deployment.database_state_compatible(migrated_before, migrated_after),
        )
        migrated_after['counts']['records'] = 2
        with self.assertRaisesRegex(RuntimeError, 'Existing application data changed'):
            deployment.database_state_compatible(migrated_before, migrated_after)

    def test_database_state_hashes_every_application_table(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'database.sqlite'
            connection = sqlite3.connect(path)
            connection.executescript('''
                CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
                INSERT INTO schema_migrations VALUES (1, 'fixture');
                CREATE TABLE users(id TEXT PRIMARY KEY, username TEXT, name TEXT, role TEXT, password_hash TEXT, device_limit INTEGER, created_at TEXT);
                INSERT INTO users VALUES ('u1', 'admin', 'Administrator', 'admin', '', 10, 'fixture');
                CREATE TABLE devices(id TEXT PRIMARY KEY, user_id TEXT, name TEXT, created_at TEXT);
                INSERT INTO devices VALUES ('d1', 'u1', 'TN device', 'fixture');
                CREATE TABLE sessions(id TEXT PRIMARY KEY, user_id TEXT, device_id TEXT, access_hash TEXT, refresh_hash TEXT, family TEXT, access_expires INTEGER, refresh_expires INTEGER, revoked INTEGER);
                INSERT INTO sessions VALUES ('s1', 'u1', NULL, 'a', 'r', 'f', 1, 1, 0);
                CREATE TABLE settings(user_id TEXT PRIMARY KEY, data TEXT);
                CREATE TABLE records(kind TEXT, id TEXT, owner TEXT, data TEXT, created_at TEXT);
                INSERT INTO records VALUES ('config', 'runtime', '', '{"runtime_mode":"independent"}', 'fixture');
                CREATE TABLE activation_codes(code TEXT PRIMARY KEY, product_id TEXT, remaining INTEGER, expires_at TEXT, created_at TEXT);
                CREATE TABLE redemptions(code TEXT, user_id TEXT, entitlement_id TEXT);
                CREATE TABLE payments(id TEXT PRIMARY KEY, user_id TEXT, product_id TEXT, status TEXT, amount INTEGER, currency TEXT, duration_days INTEGER, created_at TEXT);
                INSERT INTO payments VALUES ('p1', 'u1', 'product', 'pending', 0, 'VND', 30, 'fixture');
                CREATE TABLE payment_events(event_id TEXT PRIMARY KEY, order_id TEXT, status TEXT, created_at TEXT);
                CREATE TABLE entitlements(id TEXT PRIMARY KEY, user_id TEXT, product_id TEXT, source TEXT, starts_at TEXT, expires_at TEXT);
                INSERT INTO entitlements VALUES ('e1', 'u1', 'product', 'fixture', 'fixture', 'fixture');
                CREATE TABLE link_codes(code TEXT PRIMARY KEY, user_id TEXT, device_id TEXT, status TEXT, expires_at TEXT, linked_user_id TEXT, source TEXT);
                CREATE TABLE speech_provider_checks(kind TEXT, provider TEXT, last_success_utc TEXT);
                CREATE TABLE deepgram_usage(month_utc TEXT PRIMARY KEY, audio_ms INTEGER);
                CREATE TABLE azure_tts_usage(month_utc TEXT PRIMARY KEY, chars INTEGER);
                CREATE TABLE managed_roads(id TEXT PRIMARY KEY, kind TEXT, latitude REAL, longitude REAL, data TEXT);
                CREATE VIRTUAL TABLE managed_road_index USING rtree(id,min_lat,max_lat,min_lon,max_lon);
            ''')
            connection.execute('INSERT INTO schema_migrations VALUES (2, ?)', ('fixture-v2',))
            first = deployment.database_state(connection)
            connection.execute("UPDATE devices SET name='Changed but same row count' WHERE id='d1'")
            changed = deployment.database_state(connection)
            connection.close()
            self.assertNotEqual(first['table_sha256']['devices'], changed['table_sha256']['devices'])
            self.assertNotEqual(first, changed)

    def test_process_executable_is_checked_through_its_root_namespace(self):
        release = '/srv/tn-assistant/releases/candidate'
        with patch.object(deployment.os.path, 'samefile', return_value=True) as samefile:
            self.assertTrue(deployment.process_executable_matches(1234, release))
        samefile.assert_called_once_with(
            '/proc/1234/exe',
            '/proc/1234/root/srv/tn-assistant/releases/candidate/tn-assistant',
        )

    def test_candidate_failure_restores_previous_symlink_without_database_restore(self):
        with tempfile.TemporaryDirectory() as temporary:
            base = Path(temporary)
            releases = base / 'releases'
            releases.mkdir()
            previous = releases / 'previous'
            candidate = releases / 'candidate'
            previous.mkdir()
            candidate.mkdir()
            current = base / 'current'
            current.write_text('symlink placeholder')
            active_target = {'path': previous}

            def fake_atomic_switch(_current, expected, target):
                if active_target['path'] != expected:
                    raise RuntimeError('Current release changed concurrently; refusing symlink replacement')
                active_target['path'] = target

            recoveries = []
            with patch.object(deployment, 'atomic_switch', side_effect=fake_atomic_switch) as switch:
                with patch.object(deployment.remote, 'run') as run:
                    with self.assertRaisesRegex(RuntimeError, 'previous executable restored'):
                        deployment.activate(
                            current,
                            previous,
                            candidate,
                            lambda: (_ for _ in ()).throw(RuntimeError('health failed')),
                            lambda: recoveries.append('healthy'),
                        )
            self.assertEqual(previous, active_target['path'])
            self.assertEqual(['healthy'], recoveries)
            self.assertEqual([call(['systemctl', 'restart', deployment.SERVICE])] * 2, run.call_args_list)
            self.assertEqual(2, switch.call_count)

    def test_irreversible_migration_retains_candidate_without_old_binary_rollback(self):
        with tempfile.TemporaryDirectory() as temporary:
            base = Path(temporary)
            previous = base / 'previous'
            candidate = base / 'candidate'
            previous.mkdir()
            candidate.mkdir()
            current = base / 'current'
            current.write_text('symlink placeholder')
            active_target = {'path': previous}

            def fake_atomic_switch(_current, expected, target):
                if active_target['path'] != expected:
                    raise RuntimeError('Current release changed concurrently; refusing symlink replacement')
                active_target['path'] = target

            retained = []
            recovered = []
            with patch.object(deployment, 'atomic_switch', side_effect=fake_atomic_switch) as switch:
                with patch.object(deployment.remote, 'run') as run:
                    with self.assertRaisesRegex(RuntimeError, 'old executable was not restored'):
                        deployment.activate(
                            current,
                            previous,
                            candidate,
                            lambda: (_ for _ in ()).throw(RuntimeError('postflight failed')),
                            lambda: recovered.append('previous'),
                            rollback_allowed=lambda: False,
                            retain_candidate=lambda: retained.append(active_target['path']),
                        )

            self.assertEqual(candidate, active_target['path'])
            self.assertEqual([candidate], retained)
            self.assertEqual([], recovered)
            self.assertEqual(1, switch.call_count)
            self.assertEqual([call(['systemctl', 'restart', deployment.SERVICE])], run.call_args_list)

    def test_irreversible_migration_reports_candidate_recovery_failure(self):
        with tempfile.TemporaryDirectory() as temporary:
            base = Path(temporary)
            previous = base / 'previous'
            candidate = base / 'candidate'
            previous.mkdir()
            candidate.mkdir()
            current = base / 'current'
            current.write_text('symlink placeholder')
            active_target = {'path': previous}

            def fake_atomic_switch(_current, expected, target):
                if active_target['path'] != expected:
                    raise RuntimeError('Current release changed concurrently; refusing symlink replacement')
                active_target['path'] = target

            with patch.object(deployment, 'atomic_switch', side_effect=fake_atomic_switch) as switch:
                with patch.object(deployment.remote, 'run') as run:
                    with self.assertRaisesRegex(RuntimeError, 'candidate recovery failed'):
                        deployment.activate(
                            current,
                            previous,
                            candidate,
                            lambda: (_ for _ in ()).throw(RuntimeError('postflight failed')),
                            lambda: None,
                            rollback_allowed=lambda: False,
                            retain_candidate=lambda: (_ for _ in ()).throw(RuntimeError('health failed')),
                        )

            self.assertEqual(candidate, active_target['path'])
            self.assertEqual(1, switch.call_count)
            self.assertEqual([call(['systemctl', 'restart', deployment.SERVICE])], run.call_args_list)

    def test_rehearsal_restarts_only_its_isolated_unit_on_failure(self):
        unit = 'tn-stage-rollback-test.service'
        with patch.object(deployment, 'atomic_switch'), patch.object(deployment.remote, 'run') as run:
            def fail_postflight():
                raise RuntimeError('rehearsal postflight')

            with self.assertRaisesRegex(RuntimeError, 'previous executable restored'):
                deployment.activate('current', 'before', 'after', fail_postflight, lambda: None, service=unit)
        self.assertEqual([call(['systemctl', 'restart', unit])] * 2, run.call_args_list)

    def test_static_backup_is_complete_and_private_copy_matches_live_hashes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            web = root / 'web'
            web.mkdir()
            (web / 'index.html').write_text('<main>dashboard</main>')
            (web / 'assets').mkdir()
            (web / 'assets' / 'app.js').write_text('export const ready = true;')
            destination = root / 'backup' / 'static'
            destination.parent.mkdir()

            before = deployment.backup_static(web, destination, public=True)

            self.assertEqual(before, deployment.static_inventory(destination))
            self.assertEqual('<main>dashboard</main>', (destination / 'index.html').read_text())
            self.assertEqual('export const ready = true;', (destination / 'assets' / 'app.js').read_text())

    def test_public_static_verification_checks_local_and_reverse_proxy_hashes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            web = root / 'web'
            source = root / 'release-static'
            web.mkdir()
            source.mkdir()
            content = b'<main>dashboard</main>'
            (web / 'index.html').write_bytes(content)
            (source / 'index.html').write_bytes(content)
            with patch.object(deployment, 'WEB', web), patch.object(deployment.remote, 'request', return_value=(200, content)) as request:
                result = deployment.verify_static_install(source)
            request.assert_called_once_with('https://assistant.tnfastvn.com/index.html', decode_json=False)
            self.assertEqual({'static_verified': True, 'static_file_count': 1}, result)

            with patch.object(deployment, 'WEB', web), patch.object(deployment.remote, 'request', return_value=(200, b'old dashboard')):
                with self.assertRaisesRegex(RuntimeError, 'Public dashboard content differs'):
                    deployment.verify_static_install(source)

    def test_static_install_keeps_host_files_and_restores_the_previous_dashboard(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            web = root / 'web'
            web.mkdir()
            (web / 'index.html').write_text('old dashboard')
            (web / '.htaccess').write_text('host rule')
            (web / 'assets').mkdir()
            (web / 'assets' / 'old.js').write_text('old bundle')
            candidate = root / 'candidate'
            candidate.mkdir()
            (candidate / 'index.html').write_text('new dashboard')
            (candidate / 'assets').mkdir()
            (candidate / 'assets' / 'new.js').write_text('new bundle')
            backup = root / 'backup'
            before = deployment.backup_static(web, backup, public=True)

            with patch.object(deployment.remote, 'WEB', web):
                deployment.remote.static_install(candidate)
                self.assertEqual('new dashboard', (web / 'index.html').read_text())
                self.assertTrue((web / '.htaccess').is_file())
                self.assertFalse((web / 'assets' / 'old.js').exists())
                deployment.remote.static_install(backup)

            self.assertEqual(before, deployment.static_inventory(web, public=True))


if __name__ == '__main__':
    unittest.main()
