// webpack.config.js
const path = require('path');
const MiniCssExtractPlugin = require('mini-css-extract-plugin');
const CssMinimizerPlugin = require('css-minimizer-webpack-plugin');

const buildDate = new Date().toISOString().slice(0, 10);

module.exports = {
    mode: 'production',
    entry: {
        scripts: [
            // './static/js/webmention.js', // still need to load alone because of parameters
            './static/js/ytlite.js',
            './static/js/highlight-helper.js',
            './static/js/scroll-button.js',
        ],
        styles: [
            './static/css/pico/indigo.css',
            './static/css/v2-styles.css',
            './static/css/webmention.css',
            './static/css/ytlite.css',
            './static/css/atom-one-dark.min.css',
            './static/css/kindy.css',
        ],
    },
    output: {
        path: path.resolve(__dirname, 'static/dist'),
        filename: `js/[name]-${buildDate}.min.js`,
        clean: true,
    },
    module: {
        rules: [
            {
                test: /\.css$/i,
                use: [
                    MiniCssExtractPlugin.loader,
                    {
                        loader: 'css-loader',
                        options: {
                            url: {
                                filter: (url) => !url.startsWith('/'),
                            },
                        },
                    },
                ],
            },
        ],
    },
    plugins: [
        new MiniCssExtractPlugin({
            filename: `css/[name]-${buildDate}.min.css`,
        }),
    ],
    optimization: {
        minimizer: [
            '...', // keeps Webpack's default JS minimizer (Terser)
            new CssMinimizerPlugin(),
        ],
    },
};