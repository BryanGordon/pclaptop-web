import {defineField, defineType} from 'sanity'
import {firstInvalidSlug} from '../slug'

export const filterVocabulary = defineType({
  name: 'filterVocabulary',
  title: 'Vocabulario de filtros',
  type: 'document',
  fields: [
    defineField({
      name: 'brand',
      title: 'Marcas',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
    defineField({
      name: 'cpu',
      title: 'CPUs',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
    defineField({
      name: 'gpuSeries',
      title: 'Series de GPU',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
    defineField({
      name: 'ram',
      title: 'Capacidades de RAM',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
    defineField({
      name: 'storage',
      title: 'Almacenamiento',
      type: 'array',
      of: [{type: 'string'}],
      options: {layout: 'tags'},
      validation: (Rule) =>
        Rule.unique().custom((values) => {
          const invalid = firstInvalidSlug(values)
          return invalid ? `"${invalid}" no es un slug válido.` : true
        }),
    }),
  ],
  preview: {
    prepare: () => ({title: 'Vocabulario de filtros'}),
  },
})
