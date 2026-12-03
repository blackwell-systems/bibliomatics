import unittest
from evaluate import is_exact, prepare, score

class EvaluationTest(unittest.TestCase):
    def setUp(self):
        self.tasks = [{"id":"test","family":"fixture","question":"Return IDs.","expected":{"status":"complete","items":["a"]},"arms":[{"name":"json_rows","instructions":"rows","payload":"fixture"},{"name":"gcf_graph","instructions":"graph","payload":"fixture"}]}]

    def test_blinding_and_determinism(self):
        requests, keys = prepare(self.tasks)
        self.assertEqual((requests,keys),prepare(self.tasks))
        self.assertEqual(set(requests[0]),{"request_id","prompt"})
        self.assertNotIn("expected",requests[0])
        self.assertEqual(len(keys),2)

    def test_exact_shape(self):
        expected=self.tasks[0]["expected"]
        self.assertTrue(is_exact({"status":"complete","items":["a"]},expected))
        for bad in ({"status":"complete","items":["a","a"]},{"status":"stale","items":["a"]},{"status":"complete","items":["a"],"extra":1},{"status":"complete","items":[1]},None):
            self.assertFalse(is_exact(bad,expected))

    def test_pairing(self):
        _,keys=prepare(self.tasks)
        rows=[{"model":"fixture-not-model","repeat":0,"request_id":k["request_id"],"response":k["expected"] if k["arm"]=="json_rows" else {"status":"invalid","items":[]}} for k in keys]
        result=score(keys,rows)
        self.assertEqual(result["paired_comparisons"][0]["task_mean_accuracy_delta"],-1)
        self.assertEqual(result["missing_responses_in_observed_model_repeats"],0)
        self.assertEqual(score(keys,rows[:1])["missing_responses_in_observed_model_repeats"],1)
        with self.assertRaises(ValueError):
            score(keys,rows+rows)

if __name__=="__main__":
    unittest.main()
