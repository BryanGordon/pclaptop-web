/**
 * Contact data for the whole site (footer and contact page).
 *
 * The email and the location come from the project: `ventas@pclaptop.com` was
 * already the footer address and the user gave "Parque La Carolina, Quito,
 * Ecuador". The phone is still a placeholder (`+00 000 000 000`), same as the
 * footer had, until the client supplies the real number.
 */
export const CONTACT = {
  email: 'ventas@pclaptop.com',
  /** Provisional: replace with the real store phone. */
  phone: '+00 000 000 000',
  /** Provisional: replace with the real store phone. */
  phoneHref: 'tel:+000000000',
  address: 'Parque La Carolina, Quito, Ecuador',
  /**
   * OpenStreetMap embed centred on Parque La Carolina. The coordinates come
   * from Nominatim for that park; the marker is its centre, not a store door.
   * The bbox is park-scale and roughly 3.26:1 (the map box ratio) so the embed
   * does not zoom out to fit a taller area.
   */
  mapEmbedSrc:
    'https://www.openstreetmap.org/export/embed.html?bbox=-78.4912027%2C-0.185873%2C-78.4782027%2C-0.181873&layer=mapnik&marker=-0.183873%2C-78.4847027',
  mapHref:
    'https://www.openstreetmap.org/?mlat=-0.183873&mlon=-78.4847027#map=16/-0.183873/-78.4847027',
}

export interface SocialLink {
  label: string
  href: string
  icon: string
}

/** Shared WhatsApp entry point used by the footer, contact and orders pages. */
export const WHATSAPP_URL =
  'https://api.whatsapp.com/send/?phone=593962520315&text=Hola%2C+estoy+en+la+web+necesito+ayuda.&type=phone_number&app_absent=0'

/**
 * Social profiles shown in the footer and on the contact page.
 */
export const SOCIAL_LINKS: SocialLink[] = [
  {
    label: 'Instagram',
    href: 'https://www.instagram.com/pclaptop.ec',
    icon: 'icon-instagram',
  },
  {
    label: 'Facebook',
    href: 'https://www.facebook.com/pclaptopquito/',
    icon: 'icon-facebook',
  },
  {
    label: 'WhatsApp',
    href: WHATSAPP_URL,
    icon: 'icon-whatsapp',
  },
]
