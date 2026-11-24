import unittest

from craweb.storage import sha256_json, slugify


class StorageTests(unittest.TestCase):
    def test_slugifies_vietnamese_text(self) -> None:
        self.assertEqual(slugify("Dân số và lao động"), "dan-so-va-lao-dong")

    def test_hash_is_independent_of_dictionary_order(self) -> None:
        self.assertEqual(sha256_json({"a": 1, "b": 2}), sha256_json({"b": 2, "a": 1}))


if __name__ == "__main__":
    unittest.main()

