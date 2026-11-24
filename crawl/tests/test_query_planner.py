import unittest

from craweb.models import PxDimension, PxTableMetadata
from craweb.query_planner import count_cells, plan_all_values


class QueryPlannerTests(unittest.TestCase):
    def _metadata(self) -> PxTableMetadata:
        return PxTableMetadata(
            database_id="population",
            table_id="V02.01.px",
            title="Population",
            dimensions=(
                PxDimension(
                    code="geo",
                    text="Geography",
                    values=tuple(str(i) for i in range(70)),
                    value_texts=tuple(str(i) for i in range(70)),
                ),
                PxDimension(
                    code="year",
                    text="Year",
                    values=tuple(str(i) for i in range(15)),
                    value_texts=tuple(str(i) for i in range(15)),
                    is_time=True,
                ),
                PxDimension(
                    code="indicator",
                    text="Indicator",
                    values=("0", "1", "2"),
                    value_texts=("Area", "Population", "Density"),
                ),
            ),
        )

    def test_keeps_small_query_in_one_batch(self) -> None:
        batches = plan_all_values(self._metadata(), max_cells=5_000)
        self.assertEqual(len(batches), 1)
        self.assertEqual(batches[0].cell_count, 3_150)

    def test_splits_without_losing_or_duplicating_cells(self) -> None:
        batches = plan_all_values(self._metadata(), max_cells=500)
        self.assertGreater(len(batches), 1)
        self.assertTrue(all(batch.cell_count <= 500 for batch in batches))
        self.assertEqual(sum(batch.cell_count for batch in batches), 3_150)

    def test_payload_preserves_dimension_order(self) -> None:
        batch = plan_all_values(self._metadata(), max_cells=5_000)[0]
        payload = batch.payload("json-stat2")
        self.assertEqual(
            [item["code"] for item in payload["query"]],
            ["geo", "year", "indicator"],
        )
        self.assertEqual(payload["response"]["format"], "json-stat2")
        self.assertEqual(count_cells(batch.selections), 3_150)


if __name__ == "__main__":
    unittest.main()

