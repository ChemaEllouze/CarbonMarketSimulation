// Deterministic price series used as a fixture by the tests.
const TURN_COUNT = 250;
const MOVING_AVERAGE_WINDOW = 25;
const BUBBLE_START_TURN = 121;
const BUBBLE_END_TURN = 150;

const roundToTwoDecimals = value => Number(value.toFixed(2));

export function createMockPriceSeries() {
  const series = Array.from({ length: TURN_COUNT }, (_, index) => {
    const turn = index + 1;
    const fundamental = 78 + turn * 0.04 + 1.6 * Math.sin(turn / 28);
    const oscillation = 2.8 * Math.sin(turn / 7) + 1.1 * Math.cos(turn / 3.4);
    const bubble = turn >= BUBBLE_START_TURN && turn <= BUBBLE_END_TURN;

    return {
      turn,
      price: roundToTwoDecimals(fundamental + oscillation + (bubble ? fundamental * 0.4 : 0)),
      fundamental: roundToTwoDecimals(fundamental),
      movingAverage: null,
      bubble,
    };
  });

  for (let index = MOVING_AVERAGE_WINDOW - 1; index < series.length; index += 1) {
    const windowStart = index - MOVING_AVERAGE_WINDOW + 1;
    const windowTotal = series
      .slice(windowStart, index + 1)
      .reduce((total, point) => total + point.price, 0);

    series[index].movingAverage = roundToTwoDecimals(windowTotal / MOVING_AVERAGE_WINDOW);
  }

  return Object.freeze(series.map(point => Object.freeze(point)));
}
