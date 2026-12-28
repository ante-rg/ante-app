import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Sparkline } from './Sparkline';

describe('Sparkline', () => {
  it('draws one hidden svg with an end dot', () => {
    const values = Array.from({ length: 30 }, (_, i) => i / 30);
    const { container } = render(<Sparkline values={values} />);
    expect(container.querySelectorAll('svg')).toHaveLength(1);
    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    expect(container.querySelector('circle')).not.toBeNull();
  });

  it('renders nothing when all values are null', () => {
    const { container } = render(<Sparkline values={[null, null]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('draws a dot for a week between two gaps', () => {
    const { container } = render(<Sparkline values={[null, 0.2, null, 0.3, 0.4]} />);
    const lone = container.querySelector('polyline') as SVGPolylineElement;
    expect(lone.getAttribute('points')?.split(' ')).toHaveLength(2);
    expect(lone).toHaveAttribute('stroke-linecap', 'round');
  });

  it('breaks the line at a null', () => {
    const { container } = render(<Sparkline values={[0.1, null, 0.2, 0.3]} />);
    expect(container.querySelectorAll('polyline')).toHaveLength(2);
  });

  it('keeps the same shape whatever the size of the scores', () => {
    const points = (values: number[]) =>
      (
        render(<Sparkline values={values} />)
          .container.querySelector('polyline')
          ?.getAttribute('points') ?? ''
      )
        .split(' ')
        .map((p) => Number(p.split(',')[1]).toFixed(3));
    expect(points([0.002, 0.004, 0.003])).toEqual(points([0.2, 0.4, 0.3]));
  });

  it('draws a flat line for a constant score of 0', () => {
    const { container } = render(<Sparkline values={[0, 0]} />);
    expect(container.querySelector('polyline')?.getAttribute('points')).toBe('2,12 94,12');
  });
});
