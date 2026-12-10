import {defineField, defineType} from 'sanity'
import {SLUG_PATTERN, firstInvalidSlug} from '../slug'

export const productTags = defineType({
  name: 'productTags',
  title: 'Tags',
  type: 'object',
  options: {collapsible: true, collapsed: false},
  fields: [
    defineField({
      name: 'brand',
      title: 'Marca',
      type: 'string',
      description: 'Slug de la marca, por ejemplo asus.',
      validation: (Rule) => Rule.regex(SLUG_PATTERN, {name: 'slug', invert: false}),
    }),
    defineField({
      name: 'cpu',
      title: 'CPU',
      type: 'string',
      description: 'Slug de la CPU, por ejemplo intel o amd.',
      validation: (Rule) => Rule.regex(SLUG_PATTERN, {name: 'slug', invert: false}),
    }),
    defineField({
      name: 'gpuSeries',
      title: 'Serie de GPU',
      type: 'string',
      description: 'Slug de la serie, por ejemplo 40 o 50.',
      validation: (Rule) => Rule.regex(SLUG_PATTERN, {name: 'slug', invert: false}),
    }),
    defineField({
      name: 'ram',
      title: 'RAM',
      type: 'string',
      description: 'Slug de la capacidad, por ejemplo 8, 16 o 32.',
      validation: (Rule) => Rule.regex(SLUG_PATTERN, {name: 'slug', invert: false}),
    }),
    defineField({
      name: 'storage',
      title: 'Almacenamiento',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      description: 'Uno o más slugs, por ejemplo 512gb o 1tb.',
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
  ],
})
