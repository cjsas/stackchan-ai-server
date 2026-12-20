import unittest
from flash_nvs import secure_ota_url


class SecureOTATest(unittest.TestCase):
    def test_https(self):
        key = 'b' * 64
        self.assertEqual(secure_ota_url('voice.example.org', key),
                         f'https://voice.example.org/xiaozhi/ota/{key}/')
        for host, secret in [('bad/path', key), ('voice.example.org', 'short')]:
            with self.assertRaises(ValueError):
                secure_ota_url(host, secret)
