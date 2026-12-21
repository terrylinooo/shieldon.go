import postcssRTLCSS from 'postcss-rtlcss';

// VitePress lays its theme out left to right. This flips its physical
// left/right rules for pages with dir="rtl" (Arabic), so the sidebar, the
// nav bar title and the outline sit on the right there. The :where()
// prefixes keep the flipped rules at their original specificity.
export default {
  plugins: [
    postcssRTLCSS({
      ltrPrefix: ':where([dir="ltr"])',
      rtlPrefix: ':where([dir="rtl"])',
    }),
  ],
};
