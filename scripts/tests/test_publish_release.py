import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
TAG = 'v' + json.loads((ROOT / 'mygo.json').read_text())['version']
COMMIT = 'a' * 40


class PublishReleaseTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.directory = Path(self.temporary.name)
        self.assets = self.directory / 'assets'
        self.assets.mkdir()
        for manifest, names in {
            'SHA256SUMS.txt': ['GrabVault-Setup-x64.exe', 'GrabVault-Portable-x64.zip'],
            'SHA256SUMS-macos-arm64.txt': ['GrabVault-macOS-arm64.dmg'],
            'SHA256SUMS-macos-amd64.txt': ['GrabVault-macOS-amd64.dmg'],
        }.items():
            lines = []
            for name in names:
                data = ('fixture ' + name).encode()
                (self.assets / name).write_bytes(data)
                lines.append(hashlib.sha256(data).hexdigest() + '  ' + name + '\n')
            (self.assets / manifest).write_text(''.join(lines))
        self.calls = self.directory / 'calls.jsonl'
        executable = self.directory / 'gh'
        executable.write_text('''#!/usr/bin/env python3
import json, os, sys
with open(os.environ['FAKE_GH_CALLS'], 'a') as output:
    output.write(json.dumps(sys.argv[1:]) + '\\n')
operation = sys.argv[2]
if operation == 'view':
    state = os.environ.get('FAKE_GH_STATE', 'absent')
    if state == 'absent':
        sys.exit(1)
    print(json.dumps({'isDraft': state != 'published', 'targetCommitish': 'b' * 40 if state == 'foreign' else 'a' * 40}))
if operation == 'upload' and os.environ.get('FAKE_GH_UPLOAD_FAIL') == '1':
    sys.exit(1)
''')
        executable.chmod(0o755)

    def run_publish(self, state='absent', upload_fail=False, tag=TAG):
        env = dict(os.environ, PATH=str(self.directory) + os.pathsep + os.environ['PATH'],
                   GH_REPO='example/fixture', FAKE_GH_CALLS=str(self.calls),
                   FAKE_GH_STATE=state, FAKE_GH_UPLOAD_FAIL='1' if upload_fail else '0')
        result = subprocess.run([str(ROOT / 'scripts/publish-release.sh'), str(self.assets), tag, COMMIT],
                                env=env, capture_output=True, text=True)
        calls = [json.loads(line) for line in self.calls.read_text().splitlines()] if self.calls.exists() else []
        return result, calls

    def test_new_release_uploads_all_platforms_before_publication(self):
        result, calls = self.run_publish()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual([c[1] for c in calls], ['view', 'create', 'upload', 'edit'])
        self.assertIn('--draft', calls[1])
        self.assertIn('GrabVault-macOS-arm64.dmg', calls[2])
        self.assertIn('GrabVault-macOS-amd64.dmg', calls[2])
        self.assertIn('GrabVault-Setup-x64.exe', calls[2])
        self.assertIn('--draft=false', calls[3])

    def test_matching_draft_can_be_resumed(self):
        result, calls = self.run_publish(state='draft')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual([c[1] for c in calls], ['view', 'upload', 'edit'])

    def test_missing_asset_prevents_any_github_call(self):
        (self.assets / 'GrabVault-macOS-amd64.dmg').unlink()
        result, calls = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls, [])

    def test_corrupted_asset_prevents_any_github_call(self):
        (self.assets / 'GrabVault-Setup-x64.exe').write_bytes(b'corrupted')
        result, calls = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls, [])

    def test_incomplete_checksum_manifest_prevents_any_github_call(self):
        manifest = self.assets / 'SHA256SUMS.txt'
        manifest.write_text(manifest.read_text().splitlines(keepends=True)[0])
        result, calls = self.run_publish()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls, [])

    def test_published_or_foreign_release_is_never_modified(self):
        for state in ['published', 'foreign']:
            with self.subTest(state=state):
                self.calls.unlink(missing_ok=True)
                result, calls = self.run_publish(state=state)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual([c[1] for c in calls], ['view'])

    def test_upload_failure_keeps_release_in_draft(self):
        result, calls = self.run_publish(upload_fail=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual([c[1] for c in calls], ['view', 'create', 'upload'])

    def test_wrong_version_prevents_any_github_call(self):
        result, calls = self.run_publish(tag='v999.0.0')
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(calls, [])


if __name__ == '__main__':
    unittest.main()
