import type { TFunction } from "i18next";
import type { ChartAggregate } from "./chartViewModel";

/** The calculations a donut's middle names by their own word and the property they read ("평균 점수"). */
const NAMED_CALCULATIONS: ReadonlySet<ChartAggregate> = new Set(["sum", "average", "median", "min", "max", "unique"]);

/**
 * What a donut's middle says under its value when its settings give it no words of their own, and what their field
 * offers in its place: a sum, an average, a median, a least, a greatest or a count of unique values says its word
 * and the property it reads ("합계 점수", "평균 점수", "고유 태그"); a count of rows and every other calculation "합계".
 */
export function donutCenterName(t: TFunction, aggregate: ChartAggregate, propertyName: string | undefined) {
  return propertyName !== undefined && NAMED_CALCULATIONS.has(aggregate)
    ? t(`chartView:donutCenterNames.${aggregate}`, { property: propertyName })
    : t("chartView:total");
}
