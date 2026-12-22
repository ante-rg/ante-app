import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { BandSquares, playersPerSquare } from './BandSquares';

describe('BandSquares', () => {
  it('draws one square per player for a small population', () => {
    const { container } = render(<BandSquares className="pop" high={10} elevated={10} low={80} />);
    expect(container.querySelectorAll('i')).toHaveLength(100);
  });

  it('scales a large population to at most about 200 squares', () => {
    const per = playersPerSquare(10000);
    expect(per).toBe(50);
    const { container } = render(<BandSquares className="pop" high={863} elevated={863} low={8274} per={per} />);
    const n = container.querySelectorAll('i').length;
    expect(n).toBeLessThanOrEqual(201);
    expect(container.querySelectorAll('i.h').length).toBe(17);
  });

  it('keeps a band with a few players visible', () => {
    const { container } = render(<BandSquares className="pop" high={3} elevated={0} low={9997} per={50} />);
    expect(container.querySelectorAll('i.h')).toHaveLength(1);
    expect(container.querySelectorAll('i.e')).toHaveLength(0);
  });

  it('names the three bands only', () => {
    const { getByRole } = render(<BandSquares className="pop" high={1} elevated={2} low={3} />);
    expect(getByRole('img')).toHaveAccessibleName('1 high, 2 elevated, 3 low');
  });

  it('uses one player per square up to 200 players', () => {
    expect(playersPerSquare(0)).toBe(1);
    expect(playersPerSquare(200)).toBe(1);
    expect(playersPerSquare(201)).toBe(2);
  });
});
